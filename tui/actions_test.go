package tui

import (
	"errors"
	"strings"
	"testing"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

func TestActionPickerCopiesSelectedMessage(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		wantCmd    bool
		wantStatus string
		wantActing bool
	}{
		{name: "text", text: "Got it. I’ll bring the rollout note.", wantCmd: true, wantStatus: "Copying message...", wantActing: false},
		{name: "empty", text: "", wantStatus: "⚠️ This message has nothing to copy", wantActing: true},
		{name: "deleted", text: history.DeletedText, wantStatus: "⚠️ This message was deleted", wantActing: true},
	}
	for _, tt := range tests {
		m := syntheticModel(120, 36, 1)
		m.chatMessages[1].Text = tt.text
		m.acting, m.reactionTarget, m.reactionScroll = true, 1, m.chatScroll

		cmd := m.handleActionKey(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune{'c'}})
		if (cmd != nil) != tt.wantCmd {
			t.Errorf("%s: command nil = %v, want %v", tt.name, cmd == nil, !tt.wantCmd)
		}
		if m.statusMessage != tt.wantStatus {
			t.Errorf("%s: status = %q, want %q", tt.name, m.statusMessage, tt.wantStatus)
		}
		if m.acting != tt.wantActing {
			t.Errorf("%s: acting = %v, want %v", tt.name, m.acting, tt.wantActing)
		}
	}
}

func TestActionPickerShowsCopyHint(t *testing.T) {
	m := syntheticModel(120, 36, 1)
	m.acting, m.reactionTarget, m.reactionScroll = true, 1, m.chatScroll
	if hints := ansi.Strip(m.View()); !strings.Contains(hints, "c Copy") {
		t.Fatal("message picker does not advertise the copy key")
	}
}

func TestCopyResultUpdatesStatus(t *testing.T) {
	m := syntheticModel(120, 36, 1)
	m.statusMessage = "Copying message..."
	m.update(copyResult{})
	if m.statusMessage != "✅ Message copied to clipboard" {
		t.Fatalf("success status = %q", m.statusMessage)
	}

	m.statusMessage = "Copying message..."
	m.update(copyResult{err: errors.New("no clipboard helper found")})
	if !strings.Contains(m.statusMessage, "❌ Could not copy message") {
		t.Fatalf("failure status = %q", m.statusMessage)
	}
}

func TestQuoteLabelRecognisesOwnLID(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	own := types.NewJID("15550001111", types.DefaultUserServer)
	m.client = &whatsmeow.Client{Store: &store.Device{ID: &own, LID: types.NewJID("201600001162", types.HiddenUserServer)}}
	for sender, want := range map[string]string{
		"15550001111":      "You",
		"201600001162@lid": "You",
		"999900000000@lid": m.chatName(m.activeChat),
		"":                 "Message",
	} {
		msg := history.Message{ChatJID: m.activeChat, ReplySender: sender}
		if got := m.quoteLabel(msg); got != want {
			t.Errorf("quoteLabel(%q) = %q, want %q", sender, got, want)
		}
	}
}
