package main

// `whatsapp-tui send --at …` and `whatsapp-tui schedule …`: scheduling
// messages from the shell, and the command the background timer runs.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"whatsapp-tui/contacts"
	"whatsapp-tui/history"
	"whatsapp-tui/schedule"
	"whatsapp-tui/tui"
	"whatsapp-tui/whatsapp"
)

const scheduleUsage = `Scheduled messages: write now, send later.

Usage:
  whatsapp-tui send <to> --at <when> <message...>   schedule a message
  whatsapp-tui send <to> --at <when> --file <path> [caption...]
  whatsapp-tui schedule                             list scheduled messages
  whatsapp-tui schedule cancel <id>...              cancel scheduled messages
  whatsapp-tui schedule install                     send them even while the app is closed
  whatsapp-tui schedule uninstall                   stop sending while the app is closed
  whatsapp-tui schedule run                         send what's due now (the timer runs this)

<when> examples: ` + schedule.Examples + `, in 1h30m, 2026-12-31 23:59
(dates with slashes are day/month).

In the app: type /later to schedule a message; /later with no message shows
everything scheduled.

Scheduled messages are sent by the open app. 'schedule install' adds a small
background timer (systemd or cron on Linux, launchd on macOS, Task Scheduler
on Windows) that also sends them while the app is closed, as long as the
computer is on. A message more than 6 hours overdue (the computer was off)
is held back as "missed" instead of sent late; send or cancel it from the
list.
`

// runSchedule implements `whatsapp-tui schedule`.
func runSchedule(args []string) int {
	cmd := "list"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "list", "ls":
		return scheduleList()
	case "cancel", "rm", "delete":
		return scheduleCancel(args)
	case "run":
		return scheduleRun()
	case "install":
		return timerInstall()
	case "uninstall":
		return timerUninstall()
	case "help", "-h", "--help":
		fmt.Print(scheduleUsage)
		return 0
	}
	fmt.Fprintf(os.Stderr, "whatsapp-tui schedule: unknown command %q\n\n%s", cmd, scheduleUsage)
	return 2
}

// scheduleSend stores a message to send later.
func scheduleSend(req sendRequest) int {
	when, err := schedule.Parse(req.At, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, "whatsapp-tui send: --at:", err)
		return 2
	}
	if _, err := os.Stat("session.db"); err != nil {
		fmt.Fprintln(os.Stderr, "❌ no session.db here: run this in the app's folder (or use --dir), after logging in with the app once")
		return 1
	}
	store, err := history.Open("history.db")
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not open chat history:", err)
		return 1
	}
	defer store.Close()

	saved, err := contacts.LoadContacts(contactsFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not load contacts:", err)
		return 1
	}
	// Names come from local data; no need to connect to schedule.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	chat, display, err := tui.ResolveChat(ctx, whatsapp.OpenOffline(sessionDSN), store, saved, req.To)
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌", err)
		return 1
	}

	item := history.Scheduled{ChatJID: chat, Text: req.Text, SendAt: when}
	if req.File != "" {
		copyPath, err := tui.KeepScheduledFile(req.File)
		if err != nil {
			fmt.Fprintln(os.Stderr, "❌ could not keep the file for later:", err)
			return 1
		}
		item.FilePath, item.Text = copyPath, req.Caption
	}
	id, err := store.AddScheduled(item)
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not schedule:", err)
		return 1
	}

	_, appOpen := askApp(sendRequest{Action: actionScheduledChanged}, 5*time.Second)
	fmt.Printf("🕒 Scheduled for %s to %s (id %d)\n", schedule.Describe(when, time.Now()), display, id)
	if !appOpen && !timerFileExists() {
		fmt.Println("It's sent while whatsapp-tui is open. To send it even when the app is closed, run: whatsapp-tui schedule install")
	}
	return 0
}

// scheduleList prints what's scheduled.
func scheduleList() int {
	store, err := history.Open("history.db")
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not open chat history:", err)
		return 1
	}
	defer store.Close()
	list, err := store.ListScheduled("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌", err)
		return 1
	}
	if len(list) == 0 {
		fmt.Println("Nothing scheduled. Schedule with: whatsapp-tui send <to> --at <when> <message>")
	} else {
		names := localNames(store)
		now := time.Now()
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tWHEN\tTO\tMESSAGE")
		for _, item := range list {
			when := schedule.Describe(item.SendAt, now)
			switch item.Status {
			case history.ScheduledMissed:
				when = "missed (was " + when + ")"
			case history.ScheduledFailed:
				when = "failed: " + item.Error
			case history.ScheduledSending:
				when = "sending…"
			}
			to := names[item.ChatJID]
			if to == "" {
				to = item.ChatJID
				if !strings.Contains(to, "@") {
					to = "+" + to
				}
			}
			text := tui.ScheduledSummary(item)
			if r := []rune(text); len(r) > 50 {
				text = string(r[:49]) + "…"
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", item.ID, when, to, text)
		}
		w.Flush()
	}
	fmt.Println()
	if method := timerMethod(); method != "" {
		fmt.Println("Background sending: on (" + method + "), also while the app is closed.")
	} else {
		fmt.Println("Background sending: off. Messages go out while the app is open; run 'whatsapp-tui schedule install' to also send while it's closed.")
	}
	return 0
}

// localNames maps chat keys to names from local data, for listing.
func localNames(store *history.Store) map[string]string {
	names := map[string]string{}
	if client := whatsapp.OpenOffline(sessionDSN); client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		for key, name := range whatsapp.PeopleNames(ctx, client) {
			names[key] = strings.TrimPrefix(name, "~ ")
		}
		cancel()
	}
	if groups, err := store.ChatNames(); err == nil {
		for key, name := range groups {
			names[key] = name
		}
	}
	if saved, err := contacts.LoadContacts(contactsFile); err == nil {
		for _, c := range saved {
			names[c.Number] = c.Name
		}
	}
	return names
}

// scheduleCancel cancels scheduled messages by ID.
func scheduleCancel(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "whatsapp-tui schedule cancel: give the ID from 'whatsapp-tui schedule'")
		return 2
	}
	store, err := history.Open("history.db")
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not open chat history:", err)
		return 1
	}
	defer store.Close()
	code := 0
	for _, arg := range args {
		id, err := strconv.ParseInt(strings.TrimPrefix(arg, "#"), 10, 64)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ %q isn't an ID\n", arg)
			code = 2
			continue
		}
		ok, err := tui.ForgetScheduled(store, id)
		switch {
		case err != nil:
			fmt.Fprintln(os.Stderr, "❌", err)
			code = 1
		case !ok:
			fmt.Fprintf(os.Stderr, "❌ nothing to cancel with ID %d (already sent, or no such message)\n", id)
			code = 1
		default:
			fmt.Printf("Cancelled %d\n", id)
		}
	}
	askApp(sendRequest{Action: actionScheduledChanged}, 5*time.Second)
	return code
}

// runLock keeps two timer runs from connecting at once: a second
// connection would knock the first one off.
const runLock = "schedule-run.lock"

// scheduleRun sends what's due. The background timer runs it every minute,
// so it must be quick and quiet when there's nothing to do.
func scheduleRun() int {
	if _, err := os.Stat("history.db"); err != nil {
		return 0
	}
	store, err := history.Open("history.db")
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not open chat history:", err)
		return 1
	}
	defer store.Close()

	_ = store.RecoverScheduled(time.Now().Add(-10 * time.Minute))
	if due, err := store.HasDueScheduled(time.Now()); err != nil || !due {
		return 0
	}

	// The app is open: it sends them with its own connection.
	if resp, ok := askApp(sendRequest{Action: actionSendDue}, 10*time.Second); ok {
		if !resp.OK {
			fmt.Fprintln(os.Stderr, resp.Error)
		}
		return 0
	}

	unlock, err := takeLock(runLock, 10*time.Minute)
	if err != nil {
		return 0 // another run is busy
	}
	defer unlock()

	client, err := whatsapp.ConnectExisting(sessionDSN, 30*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not connect, will try again:", err)
		return 1
	}
	saver := startSaver(client, store, "unread.json")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	results := tui.SendDue(ctx, client, store, time.Now())
	cancel()

	code := 0
	names := localNames(store)
	for _, r := range results {
		to := names[r.Item.ChatJID]
		if to == "" {
			to = r.Item.ChatJID
		}
		switch {
		case r.Missed:
			fmt.Printf("missed %d to %s (was due %s)\n", r.Item.ID, to, r.Item.SendAt.Format(time.DateTime))
		case r.Err != nil:
			fmt.Printf("failed %d to %s: %v\n", r.Item.ID, to, r.Err)
			code = 1
		default:
			fmt.Printf("sent %d to %s\n", r.Item.ID, to)
		}
	}

	saver.waitQuiet(time.Second, 6*time.Second)
	client.Disconnect()
	saver.drain(3 * time.Second)
	return code
}

// takeLock creates a lock file, replacing one older than stale (left by a
// run that crashed). It returns a function that releases the lock.
func takeLock(path string, stale time.Duration) (func(), error) {
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, statErr := os.Stat(path)
		if statErr != nil || time.Since(info.ModTime()) < stale {
			return nil, errors.New("locked")
		}
		os.Remove(path)
	}
	return nil, errors.New("locked")
}
