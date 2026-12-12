//go:build capture

package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// TestWriteSyntheticCaptures writes exact ANSI dumps from syntheticModel()
// fixtures when built with -tags capture (go test -tags capture ./tui -run
// TestWriteSyntheticCaptures). No account data is involved.
func TestWriteSyntheticCaptures(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	out := filepath.Join("..", ".impeccable", "review")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, width, height, step int, setup func(*Model)) {
		m := syntheticModel(width, height, step)
		if setup != nil {
			setup(m)
		}
		if err := os.WriteFile(filepath.Join(out, name+".txt"), []byte(m.View()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("desktop", 120, 36, 1, nil)
	write("mobile", 80, 24, 1, nil)
	write("screen-contacts", 120, 36, 0, nil)
	write("screen-chats", 120, 36, 3, nil)
	write("screen-scheduled", 120, 36, stepScheduled, nil)
	write("state-form", 120, 36, 1, func(m *Model) {
		m.form = &contactForm{kind: formEditContact, title: "Edit contact", fields: []formField{{label: "Name", value: "Avery Stone"}}}
	})
	write("state-prompt", 120, 36, stepScheduled, func(m *Model) {
		m.whenPrompt, m.whenInput = true, "tomorrow 8am"
	})
	write("state-call", 120, 36, 1, func(m *Model) {
		m.activeCall = &whatsapp.CallEvent{From: "12025550102", Caller: "Mina Park"}
	})
	write("state-status", 120, 36, 1, func(m *Model) { m.statusMessage = "✅ Sent" })
	write("state-command", 120, 36, 1, func(m *Model) {
		m.messageLines = []string{"/help"}
		m.statusMessage = "Commands: /help · /later · /act · /voice · /file · /save · /play"
	})
	write("state-selection", 120, 36, 1, func(m *Model) {
		m.acting, m.reactionTarget, m.reactionScroll = true, 1, m.chatScroll
	})
	write("state-scheduled-banner", 120, 36, 1, func(m *Model) {
		m.chatScheduled = []history.Scheduled{{
			ID: 3, ChatJID: m.activeChat, Text: "Send the summary",
			SendAt: time.Now().AddDate(0, 0, 1), Status: history.ScheduledPending,
		}}
	})
	write("state-missed", 120, 36, stepScheduled, func(m *Model) {
		m.scheduledList = []history.Scheduled{
			{ID: 4, ChatJID: m.activeChat, Text: "Send the summary", SendAt: time.Now().Add(-2 * time.Hour), Status: history.ScheduledMissed},
			{ID: 5, ChatJID: "12025550102", Text: "Check the rollout", SendAt: time.Now().AddDate(0, 0, 1), Status: history.ScheduledPending},
		}
		m.schedSelected = 0
		m.statusMessage = "⚠️ 1 scheduled message was missed while the app was closed — /later to send or cancel"
	})
	write("state-unsaved", 120, 36, 1, func(m *Model) {
		m.activeChat = "12025550199"
		for i := range m.chatMessages {
			m.chatMessages[i].ChatJID = m.activeChat
		}
		m.chatScroll = m.maxChatScroll()
	})
	write("state-search-contacts", 120, 36, 0, func(m *Model) {
		m.searchQuery = "avery"
		m.filterContacts()
	})
	write("state-search-chats", 120, 36, 3, func(m *Model) {
		m.chatSearch = "mina"
		var filtered []history.Conversation
		for _, c := range m.conversations {
			if m.chatMatches(c.ChatJID, m.chatSearch) {
				filtered = append(filtered, c)
			}
		}
		m.chatList = filtered
	})
	write("state-empty-contacts", 120, 36, 0, func(m *Model) {
		m.contacts, m.filteredContacts = nil, nil
	})
	write("state-empty-chats", 120, 36, 3, func(m *Model) {
		m.chatList = nil
	})
	write("state-empty-messages", 120, 36, 1, func(m *Model) {
		m.chatMessages = nil
		m.chatScroll = 0
	})
	write("state-grouped", 120, 36, 1, func(m *Model) {
		now := time.Date(2026, 11, 29, 14, 32, 0, 0, time.Local)
		m.chatMessages = []history.Message{
			{ChatJID: m.activeChat, Text: "First check-in on the handoff.", Timestamp: now.Add(-6 * time.Minute)},
			{ChatJID: m.activeChat, Text: "Second check-in, same morning.", Timestamp: now.Add(-5 * time.Minute)},
			{ChatJID: m.activeChat, Text: "Third check-in, all set.", Timestamp: now.Add(-4 * time.Minute)},
		}
		m.chatScroll = m.maxChatScroll()
	})
	write("state-unread", 120, 36, 1, func(m *Model) {
		m.unread[m.activeChat] = 2
		m.chatScroll = m.maxChatScroll()
	})
	write("state-reactions", 120, 36, 1, func(m *Model) {
		m.chatMessages[2].Reactions = map[string]string{"me": "👍", "them": "❤️", "rowan": "👍"}
		m.chatScroll = m.maxChatScroll()
	})
	write("state-wallpaper", 120, 36, 1, func(m *Model) {
		m.chatMessages = m.chatMessages[:1]
		m.chatScroll = m.maxChatScroll()
	})
	document := func(m *Model) {
		m.chatMessages[3] = history.Message{
			ChatJID:   m.activeChat,
			Text:      "[file] rollout-notes.pdf",
			Timestamp: m.chatMessages[3].Timestamp,
			MediaType: "document",
			MediaName: "rollout-notes.pdf",
		}
		m.chatScroll = m.maxChatScroll()
	}
	write("state-document", 120, 36, 1, document)
	write("state-document-chooser", 120, 36, 1, func(m *Model) {
		document(m)
		m.openDocumentChooser(3)
	})
}
