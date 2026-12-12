package tui

import (
	"strings"
	"testing"

	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func mentionModel(t *testing.T) *Model {
	t.Helper()
	m := syntheticModel(100, 30, 1)
	m.activeChat = "120363000000000001@g.us"
	m.groups = map[string]whatsapp.Group{m.activeChat: {Members: []whatsapp.GroupMember{
		{Key: "12025550101", JID: "201234567890123@lid"}, // Avery Stone (saved contact)
		{Key: "12025550102", JID: "12025550102@s.whatsapp.net"},
		{Key: "15550009999", JID: "209999999999999@lid"}, // unknown: shown by number
	}}}
	return m
}

func TestMentionSuggestAndInsert(t *testing.T) {
	m := mentionModel(t)
	m.messageLines = []string{"hi @av"}
	list := m.mentionCandidates()
	if len(list) != 1 || list[0].Key != "12025550101" {
		t.Fatalf("candidates = %+v", list)
	}
	view := m.View()
	if !strings.Contains(ansi.Strip(view), "Tab / Enter  Mention") {
		t.Error("footer does not explain the list")
	}
	if !strings.Contains(ansi.Strip(view), "@Avery Stone") || len(strings.Split(view, "\n")) != 30 {
		t.Error("overlay missing or the view changed height")
	}
	if !m.handleMentionKey(bubbletea.KeyMsg{Type: bubbletea.KeyTab}) {
		t.Fatal("Tab not handled")
	}
	if m.messageLines[0] != "hi @Avery Stone " {
		t.Errorf("composer = %q", m.messageLines[0])
	}
	m.messageLines[0] += "see you"
	text := strings.Join(m.messageLines, "\n")
	if got := m.expandMentions(text); got != "hi @201234567890123 see you" {
		t.Errorf("expanded = %q", got)
	}
	if got := m.captionMentions(text); len(got) != 1 || got[0] != "201234567890123@lid" {
		t.Errorf("mentioned = %v", got)
	}
	// Named people come before bare numbers.
	m.messageLines = []string{"@"}
	if list := m.mentionCandidates(); list[len(list)-1].Key != "15550009999" {
		t.Errorf("unnamed member not last: %+v", list)
	}
	// An "@" inside a word (an email address) is not a mention.
	m.messageLines = []string{"mail me@av"}
	if len(m.mentionCandidates()) != 0 {
		t.Error("email address triggered mentions")
	}
	// Esc hides the list until the query changes.
	m.messageLines = []string{"@"}
	m.handleMentionKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if len(m.mentionCandidates()) != 0 {
		t.Error("Esc did not hide the list")
	}
	m.messageLines = []string{"@a"}
	if len(m.mentionCandidates()) == 0 {
		t.Error("list stayed hidden after typing")
	}
}

func TestShowMentionsByName(t *testing.T) {
	m := mentionModel(t)
	got := m.showMentions("ping @201234567890123 and @12025550102 and @15550009999")
	want := "ping @Avery Stone and @Mina Park and @15550009999"
	if got != want {
		t.Errorf("showMentions = %q, want %q", got, want)
	}
	// Direct chats only see mentions of directly known people.
	m.activeChat = "12025550101"
	if got := m.showMentions("a@b.com"); got != "a@b.com" {
		t.Errorf("email changed: %q", got)
	}
}
