package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestFindWalksMatches(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.commandFind("THE")
	if !m.finding || len(m.findMatches) != 3 {
		t.Fatalf("finding=%v matches=%v status=%q", m.finding, m.findMatches, m.statusMessage)
	}
	if m.selectionTarget() != 2 || m.statusMessage != `Match 3 of 3 for "the"` {
		t.Errorf("starts at %d, status %q", m.selectionTarget(), m.statusMessage)
	}
	m.handleFindKey(bubbletea.KeyMsg{Type: bubbletea.KeyUp})
	if m.selectionTarget() != 1 {
		t.Errorf("↑ went to %d, want the older match 1", m.selectionTarget())
	}
	view := m.View()
	if !strings.Contains(ansi.Strip(view), "Match 2 of 3") {
		t.Error("status band does not show the match count")
	}
	if !strings.Contains(view, matchStyle.Render("the")) {
		t.Error("the match is not highlighted")
	}
	if got := len(strings.Split(view, "\n")); got != 30 {
		t.Errorf("view has %d lines", got)
	}
	m.handleFindKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if m.finding || m.chatScroll != m.maxChatScroll() {
		t.Error("Esc did not return to the bottom")
	}

	m.commandFind("nothing-like-this")
	if m.finding || !strings.Contains(m.statusMessage, "No messages contain") {
		t.Errorf("no-match status = %q", m.statusMessage)
	}
}

func TestFindLoadsOlderHistory(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := syntheticModel(100, 30, 1)
	m.store = store
	start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.Local)
	for i := 0; i < 700; i++ {
		text := fmt.Sprintf("message %d", i)
		if i == 3 {
			text = "the needle is here"
		}
		store.Save(history.Message{ChatJID: m.activeChat, Text: text, Timestamp: start.Add(time.Duration(i) * time.Minute), WaID: fmt.Sprint("w", i)})
	}
	m.chatMessages, _ = store.Messages(m.activeChat, 500)
	m.commandFind("needle")
	if !m.finding || m.chatMessages[m.selectionTarget()].Text != "the needle is here" {
		t.Fatalf("old match not found: %q", m.statusMessage)
	}
}

func TestStarredWalk(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.commandStarred()
	if m.finding || m.statusMessage != "⚠️ No starred messages in this chat" {
		t.Errorf("status = %q", m.statusMessage)
	}
	m.chatMessages[0].Starred = true
	m.commandStarred()
	if !m.finding || m.selectionTarget() != 0 || m.statusMessage != "Starred message 1 of 1" {
		t.Errorf("starred: finding=%v target=%d status=%q", m.finding, m.selectionTarget(), m.statusMessage)
	}
}

func TestHighlightWords(t *testing.T) {
	got := highlightWords("Roll the rollout", []string{"roll"})
	want := matchStyle.Render("Roll") + " the " + matchStyle.Render("roll") + "out"
	if got != want {
		t.Errorf("highlightWords = %q, want %q", got, want)
	}
	if got := highlightWords("plain", nil); got != "plain" {
		t.Errorf("no words changed the text: %q", got)
	}
}
