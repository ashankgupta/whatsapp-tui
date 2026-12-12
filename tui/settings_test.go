package tui

import (
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	"github.com/charmbracelet/x/ansi"
)

func TestParseMuteArg(t *testing.T) {
	cases := []struct {
		in    string
		mute  bool
		d     time.Duration
		label string
	}{
		{"", true, 8 * time.Hour, "for 8 hours"},
		{"1w", true, 7 * 24 * time.Hour, "for 1 week"},
		{"always", true, 0, "always"},
		{"off", false, 0, ""},
		{"30m", true, 30 * time.Minute, "for 30 minutes"},
	}
	for _, c := range cases {
		mute, d, label, err := parseMuteArg(c.in)
		if err != nil || mute != c.mute || d != c.d || label != c.label {
			t.Errorf("parseMuteArg(%q) = %v %v %q %v", c.in, mute, d, label, err)
		}
	}
	if _, _, _, err := parseMuteArg("loud"); err == nil {
		t.Error("parseMuteArg(loud) succeeded")
	}
}

func TestPinnedChatsComeFirstAndRowsSayMuted(t *testing.T) {
	m := syntheticModel(100, 30, 3)
	if len(m.chatList) < 3 {
		t.Fatalf("need 3 chats, have %d", len(m.chatList))
	}
	third := m.chatList[2].ChatJID
	m.applySettings(settingsEventMsg{Chat: third, Pin: true, Pinned: true})
	m.applySettings(settingsEventMsg{Chat: third, Mute: true, MutedUntil: whatsapp.MutedForever})
	if m.chatList[0].ChatJID != third {
		t.Errorf("pinned chat is at %v, want first", m.chatList[0].ChatJID)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Pinned  ·  Muted  ·  ") {
		t.Error("the row does not say Pinned · Muted")
	}
	if got := len(strings.Split(m.View(), "\n")); got != 30 {
		t.Errorf("view has %d lines", got)
	}
	m.applySettings(settingsEventMsg{Chat: third, Mute: true})
	if m.isMuted(third) {
		t.Error("unmute from the phone was not applied")
	}
}

func TestStarMessage(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.chatMessages[1].WaID = "star-me"
	cmd := m.toggleStar(1)
	if cmd == nil || !m.chatMessages[1].Starred {
		t.Fatalf("not starred: %q", m.statusMessage)
	}
	res := cmd().(settingsResult) // no client: kept on this device
	m.handleSettingsResult(res)
	if m.statusMessage != "✅ Starred the message" {
		t.Errorf("status = %q", m.statusMessage)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "★ ") {
		t.Error("starred bubble has no ★")
	}
	// The phone unstarring it updates the open chat.
	m.applySettings(settingsEventMsg{Star: true, MessageID: "star-me", Starred: false})
	if m.chatMessages[1].Starred {
		t.Error("unstar from the phone was not applied")
	}
	m.chatMessages[0].Text = history.DeletedText
	if m.toggleStar(0); !strings.Contains(m.statusMessage, "can't be starred") {
		t.Errorf("deleted message status = %q", m.statusMessage)
	}
}
