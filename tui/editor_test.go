package tui

import (
	"errors"
	"os"
	"strings"
	"testing"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestEditorCommand(t *testing.T) {
	t.Setenv("VISUAL", "code --wait")
	t.Setenv("EDITOR", "nano")
	if got := strings.Join(editorCommand(), "|"); got != "code|--wait" {
		t.Errorf("with VISUAL = %q", got)
	}
	t.Setenv("VISUAL", "")
	if got := strings.Join(editorCommand(), "|"); got != "nano" {
		t.Errorf("with EDITOR = %q", got)
	}
	t.Setenv("EDITOR", " ")
	if got := editorCommand(); len(got) != 1 || got[0] == "" {
		t.Errorf("default = %q", got)
	}
}

func TestEditorFileRoundTrip(t *testing.T) {
	path, err := writeEditorFile("hello\nworld")
	if err != nil {
		t.Fatal(err)
	}
	got := readEditorFile(path, nil)
	if got.err != nil || got.text != "hello\nworld" {
		t.Errorf("read back %q, %v", got.text, got.err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the temporary file was not removed")
	}
}

func TestEditorResultGoesToTheComposer(t *testing.T) {
	m := syntheticModel(120, 36, 1)
	m.messageLines = []string{"typed"}
	m.Update(editorDoneMsg{text: "one\r\n\r\ntwo\r\n"})
	if got := m.commandText(); got != "one\n\ntwo" {
		t.Errorf("composer = %q", got)
	}
	if m.currentLine != 2 {
		t.Errorf("cursor on line %d, want 2", m.currentLine)
	}
	if m.isSending {
		t.Error("the message was sent")
	}

	m.Update(editorDoneMsg{err: errors.New("exit status 1")})
	if got := m.commandText(); got != "one\n\ntwo" {
		t.Errorf("a failed editor changed the composer to %q", got)
	}
}

func TestEditorKeepsTheTypedText(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	m := syntheticModel(120, 36, 1)
	m.messageLines = []string{"typed"}
	if _, cmd := m.Update(bubbletea.KeyMsg{Type: bubbletea.KeyCtrlX}); cmd == nil {
		t.Fatal("Ctrl+X did not open the editor")
	}
	if got := m.commandText(); got != "typed" {
		t.Errorf("composer after Ctrl+X = %q", got)
	}

	m.messageLines = []string{"/editor a new message"}
	if _, handled := m.runCommand(m.commandText()); !handled {
		t.Fatal("/editor was not handled")
	}
	if got := m.commandText(); got != "a new message" {
		t.Errorf("composer after /editor = %q", got)
	}
}

// A long text must not push the end of the message or the footer off screen.
func TestLongComposerShowsItsEnd(t *testing.T) {
	for name, text := range map[string]string{
		"many lines": strings.Repeat("line\n", 40) + "THE END",
		"one line":   strings.Repeat("word ", 400) + "THE END",
	} {
		m := syntheticModel(80, 24, 1)
		m.setComposer(text)
		view := ansi.Strip(m.View())
		if got := strings.Count(view, "\n") + 1; got != 24 {
			t.Errorf("%s: view is %d rows, want 24", name, got)
		}
		if !strings.Contains(view, "THE END") || !strings.Contains(view, "╰") || !strings.Contains(view, "Send") {
			t.Errorf("%s: the end of the message or the footer is cut:\n%s", name, view)
		}
		if got := len(m.composerRows()); got != 8 {
			t.Errorf("%s: composer uses %d rows, want 8", name, got)
		}
	}
}
