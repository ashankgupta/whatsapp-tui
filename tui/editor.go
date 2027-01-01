package tui

import (
	"os"
	"os/exec"
	"runtime"
	"strings"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// Ctrl+X (or /editor) opens the composer text in an external editor. The
// saved text comes back to the composer; Enter still sends it. The app is
// suspended while the editor runs.

// editorDoneMsg is delivered when the editor exits.
type editorDoneMsg struct {
	text string
	err  error
}

// editorCommand is $VISUAL, then $EDITOR, then a default for the system.
func editorCommand() []string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if fields := strings.Fields(os.Getenv(name)); len(fields) > 0 {
			return fields
		}
	}
	if runtime.GOOS == "windows" {
		return []string{"notepad"}
	}
	return []string{"vi"}
}

// commandEditor opens the editor with text, or reports why it can't.
func (m *Model) commandEditor(text string) bubbletea.Cmd {
	if !m.requireChat("editor") {
		return nil
	}
	if m.isSending {
		m.statusMessage = "Please wait for the current send to finish"
		return nil
	}
	path, err := writeEditorFile(text)
	if err != nil {
		m.statusMessage = "❌ Could not open the editor: " + err.Error()
		return nil
	}
	// Keep the text in the composer too, in case the editor fails.
	m.setComposer(text)
	argv := editorCommand()
	cmd := exec.Command(argv[0], append(argv[1:], path)...)
	return bubbletea.ExecProcess(cmd, func(err error) bubbletea.Msg {
		return readEditorFile(path, err)
	})
}

func writeEditorFile(text string) (string, error) {
	f, err := os.CreateTemp("", "whatsapp-message-*.txt")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// readEditorFile collects the saved text and removes the file.
func readEditorFile(path string, runErr error) editorDoneMsg {
	defer os.Remove(path)
	if runErr != nil {
		return editorDoneMsg{err: runErr}
	}
	data, err := os.ReadFile(path)
	return editorDoneMsg{text: string(data), err: err}
}

func (m *Model) handleEditorDone(msg editorDoneMsg) {
	if msg.err != nil {
		m.statusMessage = "❌ Editor failed, the message is unchanged: " + msg.err.Error()
		return
	}
	text := strings.NewReplacer("\r\n", "\n", "\t", "    ").Replace(msg.text)
	m.setComposer(strings.TrimRight(text, "\n"))
}

// setComposer replaces the composer text, with the cursor at the end.
func (m *Model) setComposer(text string) {
	wasBottom := m.chatScroll >= m.maxChatScroll()
	m.messageLines = strings.Split(text, "\n")
	m.currentLine = len(m.messageLines) - 1
	m.keepChatBottom(wasBottom)
}
