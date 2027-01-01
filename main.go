package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	bubbletea "github.com/charmbracelet/bubbletea"
	_ "modernc.org/sqlite"

	"whatsapp-tui/contacts"
	"whatsapp-tui/history"
	"whatsapp-tui/tui"
	"whatsapp-tui/whatsapp"
)

// Set at build time via -ldflags by GoReleaser.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// contactsFile holds the names the user saved; created on first run.
const contactsFile = "contacts.json"

// startDir is the folder the command was run from, before --dir or
// useDataNextToProgram switch folders; relative file names refer to it.
var startDir, _ = os.Getwd()

// startupChat is set by `--open <chat>`: the app starts in that conversation.
var startupChat string

// absFromStart makes a path the user typed absolute, relative to startDir.
func absFromStart(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	if strings.HasPrefix(path, "~"+string(filepath.Separator)) || path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimLeft(path[1:], `/\`)), nil
		}
	}
	if startDir == "" {
		return filepath.Abs(path)
	}
	return filepath.Join(startDir, path), nil
}

func main() {
	args := os.Args[1:]

	// --dir <folder> runs with the data in another folder.
	dirGiven := false
	if len(args) >= 1 && (args[0] == "--dir" || args[0] == "-C") {
		dirGiven = true
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "whatsapp-tui: --dir needs a folder")
			os.Exit(2)
		}
		if err := os.Chdir(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, "whatsapp-tui:", err)
			os.Exit(1)
		}
		args = args[2:]
	}

	// --open <chat> only applies when the app itself is started. The `open`
	// subcommand takes its chat as a positional argument instead.
	var err error
	args, startupChat, err = takeStartupOpen(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "whatsapp-tui:", err)
		os.Exit(2)
	}

	if len(args) > 0 {
		switch args[0] {
		case "--version", "-v", "version":
			fmt.Printf("whatsapp-tui %s (commit %s, built %s)\n", version, commit, date)
			return
		case "--help", "-h", "help":
			fmt.Print(mainUsage)
			return
		case "send":
			if !dirGiven {
				useDataNextToProgram()
			}
			os.Exit(runSend(args[1:]))
		case "open":
			if !dirGiven {
				useDataNextToProgram()
			}
			os.Exit(runOpen(args[1:]))
		case "schedule":
			if !dirGiven {
				useDataNextToProgram()
			}
			os.Exit(runSchedule(args[1:]))
		case "daemon":
			if !dirGiven {
				useDataNextToProgram()
			}
			os.Exit(runDaemon())
		case "completion":
			os.Exit(runCompletion(args[1:]))
		case "__names":
			if !dirGiven {
				useDataNextToProgram()
			}
			os.Exit(runNames(args[1:]))
		default:
			fmt.Fprintf(os.Stderr, "whatsapp-tui: unknown command %q\n\n%s", args[0], mainUsage)
			os.Exit(2)
		}
	}

	runApp()
}

// runApp opens the terminal UI.
func runApp() {
	contactsList, err := contacts.LoadContacts(contactsFile)
	if err != nil {
		fmt.Println("💥 Could not load contacts:", err)
		os.Exit(1)
	}

	// Open persistent chat history
	store, err := history.Open("history.db")
	if err != nil {
		fmt.Println("💥 Could not open chat history:", err)
		os.Exit(1)
	}
	defer store.Close()

	// Claim the control socket first, so `whatsapp-tui send` and the
	// background timer use this app instead of connecting during startup.
	control := listenControl()
	defer control.close()

	// Connect to WhatsApp (session is persisted in session.db)
	client := whatsapp.Connect(sessionDSN)

	// Listen for incoming messages, calls, archive changes, read receipts and
	// name updates.
	incoming := whatsapp.Listen(client)
	incomingCalls := whatsapp.ListenCalls(client)
	archiveEvents := whatsapp.ListenArchive(client)
	readEvents := whatsapp.ListenRead(client)
	nameEvents := whatsapp.ListenNames(client)
	settingsEvents := whatsapp.ListenSettings(client)
	receiptEvents := whatsapp.ListenReceipts(client)

	// Check for Sixel image support before the TUI takes over the terminal
	tui.DetectGraphics()

	model := tui.NewModel(contactsFile, contactsList, client, incoming, incomingCalls, archiveEvents, readEvents, nameEvents, store, "unread.json").
		WithEvents(settingsEvents, receiptEvents)
	p := bubbletea.NewProgram(model,
		bubbletea.WithAltScreen(), bubbletea.WithMouseCellMotion())

	// Let `whatsapp-tui send` use this connection while the app is open.
	control.serve(client, store, p)

	// Give the terminal a stable title so the notification's "Open chat"
	// action can focus this window instead of starting another copy.
	fmt.Fprint(os.Stdout, "\x1b]0;whatsapp-tui\x07")

	// `--open <chat>` is queued before the event loop starts; Program.Send
	// blocks until it is running, so do it from a goroutine.
	if startupChat != "" {
		chat := startupChat
		go p.Send(tui.OpenChat(chat))
	}

	_, err = p.Run()
	model.SaveOpenDraft()
	if err != nil {
		control.close()
		fmt.Println("💥 App crashed:", err)
		os.Exit(1)
	}
}
