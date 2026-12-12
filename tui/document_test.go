package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func documentFixture(t *testing.T) *Model {
	t.Helper()
	m := syntheticModel(120, 36, 1)
	path := filepath.Join(t.TempDir(), "rollout-notes.pdf")
	if err := os.WriteFile(path, []byte("synthetic document"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
	m.chatMessages = []history.Message{
		{ChatJID: m.activeChat, Text: "Before the file", Timestamp: base},
		{
			ChatJID:   m.activeChat,
			Text:      "[file] rollout-notes.pdf",
			Timestamp: base.Add(time.Minute),
			MediaType: "document",
			MediaName: "rollout-notes.pdf",
			MediaPath: path,
		},
		{ChatJID: m.activeChat, Text: "After the file", Timestamp: base.Add(2 * time.Minute), FromMe: true},
	}
	m.chatScroll = m.maxChatScroll()
	return m
}

func leftClick(x, y int) bubbletea.MouseMsg {
	return bubbletea.MouseMsg{
		X: x, Y: y,
		Button: bubbletea.MouseButtonLeft,
		Action: bubbletea.MouseActionPress,
	}
}

func TestDocumentClickMapsToBubble(t *testing.T) {
	m := documentFixture(t)
	lines, owners := m.visibleChatLines()
	rendered := strings.Split(ansi.Strip(m.renderChatMessages()), "\n")
	if len(rendered) != len(lines) {
		t.Fatalf("rendered %d rows, visible lines %d", len(rendered), len(lines))
	}
	row := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if rendered[i] != line {
			t.Errorf("row %d drifted: rendered %q, visible %q", i, rendered[i], line)
		}
		if strings.Contains(line, "[file] rollout-notes.pdf") {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("document bubble is not visible")
	}
	if !owners[row].bubble || owners[row].message != 1 {
		t.Fatalf("document row owner = %+v", owners[row])
	}
	if got := m.documentIndexAtMouse(leftClick(8, m.chatBodyTopRow()+row)); got != 1 {
		t.Errorf("documentIndexAtMouse = %d, want 1", got)
	}
	for i, owner := range owners {
		if owner.bubble {
			continue
		}
		if got := m.documentIndexAtMouse(leftClick(8, m.chatBodyTopRow()+i)); got >= 0 {
			t.Errorf("click on separator row %d hit message %d", i, got)
		}
		break
	}
	m.chatMessages[1].MediaType = "image"
	if got := m.documentIndexAtMouse(leftClick(8, m.chatBodyTopRow()+row)); got != -1 {
		t.Errorf("image bubble was treated as a document: %d", got)
	}
}

func TestDocumentMouseUpdate(t *testing.T) {
	m := documentFixture(t)
	_, owners := m.visibleChatLines()
	row := -1
	for i, owner := range owners {
		if owner.message == 1 && owner.bubble {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatal("document bubble has no visible row")
	}

	right := leftClick(8, m.chatBodyTopRow()+row)
	right.Button = bubbletea.MouseButtonRight
	next, _ := m.Update(right)
	if next.(*Model).docChoice != nil {
		t.Fatal("right click opened the document chooser")
	}

	next, _ = m.Update(leftClick(8, m.chatBodyTopRow()+row))
	if next.(*Model).docChoice == nil {
		t.Fatal("left press did not open the document chooser")
	}
}

func TestDocumentChooserKeyboard(t *testing.T) {
	m := documentFixture(t)
	if !m.openDocumentChooser(1) {
		t.Fatal("document chooser did not open")
	}
	if m.docChoice.cursor != documentDownload || m.docChoice.name != "rollout-notes.pdf" {
		t.Fatalf("chooser state = %+v", m.docChoice)
	}

	o := bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune("o")}
	cmd, handled := m.handleDocumentChoiceKey(o)
	if !handled || cmd == nil {
		t.Fatalf("o did not start an action: handled=%v cmd=%v", handled, cmd)
	}
	if !m.openAfterSave || !m.isSavingMedia || m.docChoice != nil {
		t.Fatalf("open action state: openAfterSave=%v saving=%v chooser=%v", m.openAfterSave, m.isSavingMedia, m.docChoice)
	}

	m.isSavingMedia, m.openAfterSave = false, false
	if !m.openDocumentChooser(1) {
		t.Fatal("document chooser did not reopen")
	}
	d := bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune("d")}
	cmd, handled = m.handleDocumentChoiceKey(d)
	if !handled || cmd == nil || m.openAfterSave {
		t.Fatalf("d did not start a save: handled=%v cmd=%v openAfterSave=%v", handled, cmd, m.openAfterSave)
	}

	m.isSavingMedia = false
	if !m.openDocumentChooser(1) {
		t.Fatal("document chooser did not reopen")
	}
	cmd, handled = m.handleDocumentChoiceKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if !handled || cmd != nil || m.docChoice != nil {
		t.Fatalf("Esc did not dismiss chooser: handled=%v cmd=%v chooser=%v", handled, cmd, m.docChoice)
	}
}

func TestDocumentChooserClick(t *testing.T) {
	m := documentFixture(t)
	if !m.openDocumentChooser(1) {
		t.Fatal("document chooser did not open")
	}
	card := m.renderDocumentChooser(m.chatLineBudget())
	plain := ansi.Strip(card)
	if !strings.Contains(plain, "[d] Download to downloads/") || !strings.Contains(plain, "[o] Open with system app") {
		t.Fatalf("chooser options are missing: %q", plain)
	}

	for i, line := range strings.Split(card, "\n") {
		plainLine := ansi.Strip(line)
		at := strings.Index(plainLine, "[o] Open with system app")
		if at < 0 {
			continue
		}
		cmd := m.handleDocumentChooserClick(leftClick(at+2, m.chatBodyTopRow()+i))
		if cmd == nil || !m.openAfterSave || m.docChoice != nil {
			t.Fatalf("Open click failed: cmd=%v openAfterSave=%v chooser=%v", cmd, m.openAfterSave, m.docChoice)
		}
		return
	}
	t.Fatal("Open option row was not rendered")
}

func TestDocumentChooserStaysInBudget(t *testing.T) {
	m := documentFixture(t)
	if !m.openDocumentChooser(1) {
		t.Fatal("document chooser did not open")
	}
	for _, budget := range []int{m.chatLineBudget(), 9, 6, 3} {
		card := m.renderDocumentChooser(budget)
		if got := strings.Count(card, "\n") + 1; got != budget {
			t.Errorf("chooser at budget %d rendered %d lines", budget, got)
		}
		if budget >= 3 {
			plain := ansi.Strip(card)
			if !strings.Contains(plain, "[d] Download") || !strings.Contains(plain, "[o] Open") {
				t.Errorf("chooser at budget %d lost its actions: %q", budget, plain)
			}
		}
	}
}

func TestDocumentCommandOpensChooser(t *testing.T) {
	m := documentFixture(t)
	cmd, ok := m.runCommand("/doc")
	if !ok || cmd != nil {
		t.Fatalf("/doc returned ok=%v cmd=%v", ok, cmd)
	}
	if m.docChoice == nil || m.docChoice.index != 1 {
		t.Fatalf("/doc chooser state = %+v", m.docChoice)
	}

	m.docChoice = nil
	m.chatMessages[1].MediaType = "image"
	if _, ok := m.runCommand("/doc"); !ok {
		t.Fatal("/doc stopped being a recognised command")
	}
	if m.docChoice != nil || !strings.Contains(m.statusMessage, "No document") {
		t.Fatalf("no-document state: chooser=%v status=%q", m.docChoice, m.statusMessage)
	}
}

func TestOpenChatClearsDocumentChooser(t *testing.T) {
	m := documentFixture(t)
	if !m.openDocumentChooser(1) {
		t.Fatal("document chooser did not open")
	}
	m.openAfterSave = true
	m.openChat(m.activeChat)
	if m.docChoice != nil || m.openAfterSave {
		t.Fatalf("switching chats kept chooser state: chooser=%v openAfterSave=%v", m.docChoice, m.openAfterSave)
	}
}

func TestDocumentDisplayName(t *testing.T) {
	if got := documentDisplayName(history.Message{MediaType: "document", MediaName: "notes.pdf"}); got != "notes.pdf" {
		t.Errorf("name from MediaName = %q", got)
	}
	if got := documentDisplayName(history.Message{MediaType: "document", Text: "📄 [file] notes.pdf"}); got != "notes.pdf" {
		t.Errorf("name from text = %q", got)
	}
	if got := documentDisplayName(history.Message{MediaType: "document", Text: "[file]"}); got != "Document" {
		t.Errorf("fallback name = %q", got)
	}
}
