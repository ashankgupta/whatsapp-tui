package main

// `whatsapp-tui open <chat>` is what the desktop notification's "Open chat"
// button runs. It asks the running app to switch chats (and focuses its
// terminal), or launches the app with that chat already open.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// takeStartupOpen removes --open from the app's own arguments. The `open`
// subcommand takes its chat positionally, so this only affects a bare app
// launch such as `whatsapp-tui --dir D --open 120...@g.us`.
func takeStartupOpen(args []string) ([]string, string, error) {
	for i := 0; i < len(args); i++ {
		if args[i] != "--open" && args[i] != "-o" {
			continue
		}
		if i+1 >= len(args) {
			return args, "", fmt.Errorf("--open needs a chat key")
		}
		chat := strings.TrimSpace(args[i+1])
		if chat == "" {
			return args, "", fmt.Errorf("--open needs a chat key")
		}
		args = append(args[:i], args[i+2:]...)
		return args, chat, nil
	}
	return args, "", nil
}

const openUsage = `Focus the WhatsApp TUI and open a chat.

Usage:
  whatsapp-tui [--dir <folder>] open <chat>

<chat> is a WhatsApp chat key, like 12025550199 or 1203630000000000@g.us.
This is normally called by the "Open chat" button on a desktop notification.
If the app is already open, its chat changes and its window is focused.
Otherwise the app is launched in a terminal with that chat open.
`

// runOpen implements `whatsapp-tui open` and returns the exit code.
func runOpen(args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Print(openUsage)
		return 0
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "whatsapp-tui open: expected one chat key")
		fmt.Fprintln(os.Stderr, "Run 'whatsapp-tui open --help' for usage.")
		return 2
	}
	chat := strings.TrimSpace(args[0])
	if chat == "" {
		fmt.Fprintln(os.Stderr, "whatsapp-tui open: the chat key is empty")
		return 2
	}

	// The control socket is claimed before login, so a click during startup
	// waits for the app to become ready just like `send` does.
	resp, handled := askApp(sendRequest{Action: actionOpenChat, To: chat}, 2*time.Minute)
	if handled {
		focusOpenWindow()
		if !resp.OK {
			fmt.Fprintln(os.Stderr, "❌", resp.Error)
			return 1
		}
		return 0
	}

	if err := launchOpenTerminal(chat); err != nil {
		fmt.Fprintln(os.Stderr, "❌", err)
		return 1
	}
	return 0
}

// launchOpenTerminal starts the app in a terminal, already showing chat. It
// deliberately does not "launch or focus": a terminal can keep the old title
// after the app exits, and focusing that stale window would not start it.
func launchOpenTerminal(chat string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not find the app binary: %w", err)
	}
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("could not find the data folder: %w", err)
	}
	args := openLaunchArgs(exe, dir, chat)

	if launcher := findExecutable("omarchy-launch-tui", "/usr/share/omarchy/bin/omarchy-launch-tui"); launcher != "" {
		launcherArgs := append([]string{"--app-id=org.omarchy.whatsapp-tui"}, args...)
		if err := exec.Command(launcher, launcherArgs...).Run(); err != nil {
			return fmt.Errorf("could not launch the app: %w", err)
		}
		return nil
	}
	if terminal := findExecutable("xdg-terminal-exec", ""); terminal != "" {
		if err := exec.Command(terminal, append([]string{"-e"}, args...)...).Run(); err != nil {
			return fmt.Errorf("could not launch the app: %w", err)
		}
		return nil
	}
	return fmt.Errorf("no terminal launcher found; run: %s --dir %s --open %s", exe, dir, chat)
}

// openLaunchArgs keeps the chat key as one argument even if it contains
// spaces, and passes the daemon's data folder explicitly: the terminal's own
// working directory may not have session.db.
func openLaunchArgs(exe, dir, chat string) []string {
	return []string{exe, "--dir", dir, "--open", chat}
}

// isWhatsAppWindow matches the app's own terminal window, not an editor or
// browser tab that merely mentions the project name.
func isWhatsAppWindow(class, title string) bool {
	class = strings.ToLower(strings.TrimSpace(class))
	title = strings.ToLower(strings.TrimSpace(title))
	return class == "whatsapp-tui" ||
		strings.HasSuffix(class, ".whatsapp-tui") ||
		title == "whatsapp-tui"
}

// focusOpenWindow raises an already running TUI. It never launches a second
// copy: when the control socket answered, the chat switch has already happened
// in that process.
func focusOpenWindow() bool {
	hyprctl := findExecutable("hyprctl", "/usr/bin/hyprctl")
	if hyprctl == "" {
		return false
	}
	out, err := exec.Command(hyprctl, "clients", "-j").Output()
	if err != nil {
		return false
	}
	var clients []struct {
		Address string `json:"address"`
		Class   string `json:"class"`
		Title   string `json:"title"`
	}
	if err := json.Unmarshal(out, &clients); err != nil {
		return false
	}
	for _, client := range clients {
		if client.Address == "" {
			continue
		}
		if !isWhatsAppWindow(client.Class, client.Title) {
			continue
		}
		address := "address:" + client.Address
		if err := exec.Command(hyprctl, "dispatch", fmt.Sprintf(`hl.dsp.focus({ window = "%s" })`, address)).Run(); err != nil {
			_ = exec.Command(hyprctl, "dispatch", "focuswindow", address).Run()
		}
		return true
	}
	return false
}
