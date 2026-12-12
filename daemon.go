package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"

	"whatsapp-tui/contacts"
	"whatsapp-tui/history"
	"whatsapp-tui/tui"
	"whatsapp-tui/whatsapp"
)

const daemonUnreadFile = "unread.json"

// runDaemon listens for messages without a terminal. It keeps unread.json up
// to date and raises desktop notifications. It steps aside whenever the TUI is
// open, because WhatsApp allows only one connection per linked device.
func runDaemon() int {
	if _, err := os.Stat("session.db"); err != nil {
		log.Println("no session.db here: run the app once and scan the QR code first")
		return 1
	}

	store, err := history.Open("history.db")
	if err != nil {
		log.Println("could not open chat history:", err)
		return 1
	}
	defer store.Close()

	saved, err := contacts.LoadContacts(contactsFile)
	if err != nil {
		log.Println("could not load contacts:", err)
		return 1
	}

	notifier := newNotifier()
	for {
		waitForDaemonSlot()
		client, err := whatsapp.ConnectExisting(sessionDSN, 30*time.Second)
		if err != nil {
			if errors.Is(err, whatsapp.ErrNotLoggedIn) {
				log.Println(err)
				return 1
			}
			log.Printf("could not connect: %v; retrying in 10s", err)
			time.Sleep(10 * time.Second)
			continue
		}

		log.Println("connected; listening for messages")
		runDaemonSession(client, store, saved, notifier)
		client.Disconnect()
		log.Println("disconnected; retrying in 30s")
		time.Sleep(30 * time.Second)
	}
}

// waitForDaemonSlot waits until no interactive app owns the connection.
func waitForDaemonSlot() {
	for appActive() {
		time.Sleep(2 * time.Second)
	}
}

// appActive asks the open TUI over its control socket. A stale socket answers
// nothing, so it does not block the daemon.
func appActive() bool {
	conn, err := net.DialTimeout("unix", controlSocket, 300*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(300 * time.Millisecond))
	if err := json.NewEncoder(conn).Encode(sendRequest{Action: actionPing}); err != nil {
		return false
	}
	var resp sendResponse
	return json.NewDecoder(conn).Decode(&resp) == nil && resp.OK && resp.Error == ""
}

// runDaemonSession handles events until another connection takes over or the
// TUI opens. The caller always disconnects the client afterwards.
func runDaemonSession(client *whatsmeow.Client, store *history.Store, saved []contacts.Contact, notifier *notifier) {
	stopped := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(stopped) }) }
	handler := client.AddEventHandler(func(evt interface{}) {
		switch evt.(type) {
		case *events.StreamReplaced, *events.LoggedOut:
			stop()
		}
	})
	defer client.RemoveEventHandler(handler)

	incoming := whatsapp.Listen(client)
	readEvents := whatsapp.ListenRead(client)
	archiveEvents := whatsapp.ListenArchive(client)
	nameEvents := whatsapp.ListenNames(client)
	receiptEvents := whatsapp.ListenReceipts(client)
	settingsEvents := whatsapp.ListenSettings(client)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	people := whatsapp.PeopleNames(ctx, client)
	groups, _ := store.ChatNames()
	if fetched := whatsapp.GroupNames(ctx, client); len(fetched) > 0 {
		groups = fetched
		_ = store.SaveChatNames(fetched)
	}
	cancel()

	reloadPeople := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		people = whatsapp.PeopleNames(ctx, client)
	}
	refetchGroups := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if fetched := whatsapp.GroupNames(ctx, client); len(fetched) > 0 {
			groups = fetched
			_ = store.SaveChatNames(fetched)
		}
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-stopped:
			return
		case <-ticker.C:
			if appActive() {
				return
			}
		case msg, ok := <-incoming:
			if !ok {
				return
			}
			// Save everything: WhatsApp delivers each message to this linked
			// device once, so whatever the daemon drops never reaches the app.
			// That includes our own messages sent from the phone, reactions,
			// edits, deletes and archived chats; those only skip the
			// notification and the unread count.
			inserted, err := tui.SaveIncoming(store, msg)
			if err != nil {
				log.Printf("could not save message: %v", err)
				continue
			}
			if !shouldNotify(msg, inserted, whatsapp.IsArchived(client, msg.Chat)) {
				continue
			}
			tui.AddUnread(daemonUnreadFile, msg.Chat)
			if whatsapp.GetChatSettings(client, msg.Chat).Muted(time.Now()) {
				continue // muted chats count as unread but stay quiet, as on the phone
			}
			title := tui.DisplayName(msg.Chat, saved, people, groups)
			notifier.add(msg.Chat, title, notificationBody(msg, msg.Chat, people))
		case ev, ok := <-readEvents:
			if !ok {
				return
			}
			tui.ClearUnread(daemonUnreadFile, ev.Chat)
		case ev, ok := <-archiveEvents:
			if !ok {
				return
			}
			if ev.Archived {
				tui.ClearUnread(daemonUnreadFile, ev.Chat)
			}
		case ev, ok := <-receiptEvents:
			if !ok {
				return
			}
			for _, id := range ev.MessageIDs {
				_ = store.SaveReceipt(id, ev.User, ev.Status, ev.Time)
			}
		case ev, ok := <-settingsEvents:
			if !ok {
				return
			}
			if ev.Star && ev.MessageID != "" {
				_, _ = store.SetStarred(ev.MessageID, ev.Starred)
			}
		case ev, ok := <-nameEvents:
			if !ok {
				return
			}
			switch {
			case ev.ReloadPeople:
				reloadPeople()
			case ev.RefetchGroups:
				refetchGroups()
			case ev.Name != "":
				groups[ev.Chat] = ev.Name
				_ = store.SaveChatNames(groups)
			}
		}
	}
}

// notificationBody keeps group notifications readable and caps long text.
// Omarchy's renderer accepts a small safe markup subset, so sender names are
// bold and all message text is escaped.
func notificationBody(msg whatsapp.IncomingMessage, chat string, people map[string]string) string {
	text := strings.TrimSpace(strings.ReplaceAll(msg.Text, "\n", " "))
	if text == "" {
		text = "New message"
	}
	sender := ""
	if msg.IsGroup || strings.HasSuffix(chat, "@g.us") {
		sender = people[msg.Sender]
		if sender == "" && msg.PushName != "" {
			sender = "~ " + msg.PushName
		}
		if sender == "" {
			sender = msg.Sender
		}
	}
	if runes := []rune(text); len(runes) > 150 {
		text = string(runes[:150]) + "…"
	}
	if runes := []rune(sender); len(runes) > 24 {
		sender = string(runes[:24]) + "…"
	}
	body := html.EscapeString(text)
	if sender != "" {
		body = "<b>" + html.EscapeString(sender) + "</b> " + body
	}
	return body
}

// notifier groups rapid messages from the same chat into one notification.
type notifier struct {
	mu      sync.Mutex
	pending map[string]*pendingNotification
}

type pendingNotification struct {
	count int
	body  string
	title string
	timer *time.Timer
}

func newNotifier() *notifier {
	return &notifier{pending: make(map[string]*pendingNotification)}
}

func (n *notifier) add(chat, title, body string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	p := n.pending[chat]
	if p == nil {
		p = &pendingNotification{title: title}
		n.pending[chat] = p
	}
	p.count++
	p.body = body
	if p.timer != nil {
		p.timer.Stop()
	}
	p.timer = time.AfterFunc(700*time.Millisecond, func() { n.flush(chat) })
}

func (n *notifier) flush(chat string) {
	n.mu.Lock()
	p := n.pending[chat]
	if p == nil {
		n.mu.Unlock()
		return
	}
	delete(n.pending, chat)
	count, title, body := p.count, p.title, p.body
	n.mu.Unlock()

	go showNotification(chat, title, body, count)
}

// showNotification prefers Omarchy's own sender: it gives the card a real app
// name, a glyph, and an "Open chat" button that focuses the TUI. notify-send is
// the fallback on other desktops.
func showNotification(chat, title, body string, count int) {
	if count > 1 {
		body = fmt.Sprintf("<b>%d new messages</b><br/>%s", count, body)
	}
	icon := notificationIcon()

	if send := findExecutable("omarchy-notification-send", "/usr/share/omarchy/bin/omarchy-notification-send"); send != "" {
		if launcher := findExecutable("omarchy-launch-or-focus-tui", "/usr/share/omarchy/bin/omarchy-launch-or-focus-tui"); launcher != "" {
			exe, err := os.Executable()
			if err != nil {
				log.Printf("could not find the app binary: %v", err)
			} else if dataDir, err := os.Getwd(); err != nil {
				log.Printf("could not find the data folder: %v", err)
			} else {
				args := omarchyNotificationArgs(title, body, icon, exe, dataDir, chat)
				if err := exec.Command(send, args...).Run(); err == nil {
					return
				} else {
					log.Printf("Omarchy notification failed, falling back: %v", err)
				}
			}
		}
	}

	args := []string{
		"-a", "WhatsApp",
		"-i", icon,
		"-c", "im.received",
		"-u", "normal",
		"-t", "7000",
		"-h", "string:x-canonical-private-synchronous:" + syncKey(chat),
		title,
		plainNotificationBody(body),
	}
	if err := exec.Command("notify-send", args...).Run(); err != nil {
		log.Printf("could not show notification: %v", err)
	}
}

// omarchyNotificationArgs builds the click action for a notification. The
// data folder is passed explicitly: the notification daemon's own working
// directory is not the one holding session.db.
func omarchyNotificationArgs(title, body, icon, exe, dataDir, chat string) []string {
	return []string{
		"--app-name", "WhatsApp",
		"-g", "󰖣",
		"-i", icon,
		"-t", "7000",
		title, body,
		"--action", "Open chat", exe, "--dir", dataDir, "open", chat,
	}
}

func findExecutable(name, fallback string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	if _, err := os.Stat(fallback); err == nil {
		return fallback
	}
	return ""
}

// plainNotificationBody is for notify-send, which does not render the small
// HTML subset Omarchy supports.
func plainNotificationBody(body string) string {
	replacer := strings.NewReplacer("<br/>", "\n", "<br>", "\n", "<b>", "", "</b>", "")
	return replacer.Replace(body)
}

func notificationIcon() string {
	for _, path := range []string{
		"/usr/share/icons/hicolor/48x48/apps/whatsapp.png",
		"/usr/share/icons/hicolor/256x256/apps/whatsapp.png",
	} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "dialog-information"
}

// syncKey makes a stable notification ID from a chat key. Non-letters and
// digits are replaced so the hint value stays safe and bounded.
func syncKey(chat string) string {
	var b strings.Builder
	b.WriteString("whatsapp-")
	for _, r := range chat {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
		if b.Len() > 60 {
			break
		}
	}
	return b.String()
}

// shouldNotify decides whether a saved message raises a notification and
// bumps the unread count: only new messages from others, outside archived
// chats. Reactions, edits and deletes change existing messages.
func shouldNotify(msg whatsapp.IncomingMessage, inserted, archived bool) bool {
	return inserted && !archived && !msg.FromMe && !msg.IsReaction && !msg.IsEdit && !msg.IsRevoke
}
