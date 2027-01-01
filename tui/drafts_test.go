package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func draftModel(t *testing.T, store *history.Store) *Model {
	t.Helper()
	m := NewModel("", nil, nil, nil, nil, nil, nil, nil, store, filepath.Join(t.TempDir(), "unread.json"))
	m.terminalWidth, m.terminalHeight = 120, 36
	m.step = 3
	return m
}

func draftStore(t *testing.T) *history.Store {
	t.Helper()
	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func typeDraft(m *Model, text string) {
	m.Update(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune(text)})
}

func pressKey(m *Model, key bubbletea.KeyType) { m.Update(bubbletea.KeyMsg{Type: key}) }

func TestDraftIsKeptPerChatAndAfterRestart(t *testing.T) {
	store := draftStore(t)
	if _, err := store.Save(history.Message{ChatJID: "111", Text: "hi", WaID: "a"}); err != nil {
		t.Fatal(err)
	}
	m := draftModel(t, store)

	m.openChat("111")
	typeDraft(m, "first line")
	pressKey(m, bubbletea.KeyCtrlN)
	typeDraft(m, "second")
	pressKey(m, bubbletea.KeyEsc)
	if m.step != 3 {
		t.Fatalf("Esc left step %d", m.step)
	}
	if list := ansi.Strip(m.renderChatsList()); !strings.Contains(list, "Draft: first line second") {
		t.Errorf("the chat list does not show the draft:\n%s", list)
	}

	m.openChat("222")
	if got := m.commandText(); got != "" {
		t.Errorf("another chat shows the draft: %q", got)
	}

	// Switching straight to another chat, as a notification does.
	typeDraft(m, "for 222")
	m.openChat("111")
	if got := m.commandText(); got != "first line\nsecond" {
		t.Errorf("draft after coming back = %q", got)
	}
	typeDraft(m, "!")
	m.SaveOpenDraft() // the app quits with the chat open

	m = draftModel(t, store)
	m.openChat("111")
	if got := m.commandText(); got != "first line\nsecond!" {
		t.Errorf("draft after a restart = %q", got)
	}
	m.openChat("222")
	if got := m.commandText(); got != "for 222" {
		t.Errorf("second draft after a restart = %q", got)
	}
}

func TestDraftGoesAwayWhenSentOrCleared(t *testing.T) {
	store := draftStore(t)
	m := draftModel(t, store)
	stored := func() int {
		drafts, err := store.Drafts()
		if err != nil {
			t.Fatal(err)
		}
		return len(drafts)
	}

	// Left while the message was still being sent.
	m.openChat("111")
	typeDraft(m, "hello")
	pressKey(m, bubbletea.KeyEsc)
	if stored() != 1 {
		t.Fatal("the draft was not stored")
	}
	m.Update(sendMessageResult{chatJID: "111", text: "hello", msgID: "x"})
	if stored() != 0 {
		t.Error("a sent message stayed as a draft")
	}

	m.openChat("111")
	typeDraft(m, "a")
	pressKey(m, bubbletea.KeyEsc)
	m.openChat("111")
	pressKey(m, bubbletea.KeyBackspace)
	pressKey(m, bubbletea.KeyEsc)
	if stored() != 0 {
		t.Error("an emptied composer stayed as a draft")
	}
}

func TestEditingDoesNotReplaceTheDraft(t *testing.T) {
	store := draftStore(t)
	m := draftModel(t, store)
	m.openChat("111")
	typeDraft(m, "my draft")
	pressKey(m, bubbletea.KeyEsc)

	m.openChat("111")
	m.editing = &history.Message{ChatJID: "111", WaID: "a", Text: "old message", FromMe: true}
	m.messageLines = []string{"old message"}
	m.openChat("222")
	m.openChat("111")
	if got := m.commandText(); got != "my draft" {
		t.Errorf("draft after leaving an edit = %q", got)
	}
}

func TestDraftKeepsMentions(t *testing.T) {
	store := draftStore(t)
	m := draftModel(t, store)
	m.openChat("123@g.us")
	typeDraft(m, "hi @Mina Park")
	m.draftMentions = map[string]string{"@Mina Park": "12025550102@s.whatsapp.net", "@Gone": "1@s.whatsapp.net"}
	pressKey(m, bubbletea.KeyEsc)

	m = draftModel(t, store)
	m.openChat("123@g.us")
	if got := m.expandMentions(m.commandText()); got != "hi @12025550102" {
		t.Errorf("mention after a restart = %q", got)
	}
	if len(m.draftMentions) != 1 {
		t.Errorf("mentions = %v, want only the one in the text", m.draftMentions)
	}
}
