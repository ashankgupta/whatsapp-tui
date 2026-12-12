package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPickerMarksFilesThenAsksForCaption(t *testing.T) {
	dir := pickerTree(t)
	m := pickerModel(t, dir)
	typeKeys(m, "a.pdf")
	m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyTab})
	m.attachInput = ""
	m.pickerFilterChanged()
	typeKeys(m, "b.txt")
	m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyTab})
	if len(m.filePick.marked) != 2 {
		t.Fatalf("marked = %v", m.filePick.marked)
	}
	m.attachInput = ""
	m.pickerFilterChanged()
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "2 marked") || !strings.Contains(view, "● A.pdf") {
		t.Error("marks are not shown")
	}

	// Enter on any file stages the marked ones for the caption step.
	typeKeys(m, "notes")
	if cmd := m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter}); cmd != nil || m.isUploading {
		t.Fatal("Enter uploaded instead of asking for a caption")
	}
	want := []string{filepath.Join(dir, "A.pdf"), filepath.Join(dir, "b.txt")}
	if fmt.Sprint(m.pendingFiles) != fmt.Sprint(want) || m.filePick != nil || m.attaching {
		t.Fatalf("pending = %v, picker open = %v", m.pendingFiles, m.filePick != nil)
	}
	view = m.View()
	if !strings.Contains(ansi.Strip(view), "📎 Sending A.pdf and 1 more") {
		t.Error("no caption banner")
	}
	if got := len(strings.Split(view, "\n")); got != m.terminalHeight {
		t.Errorf("view has %d lines, want %d", got, m.terminalHeight)
	}
	// Esc puts the files back.
	m.Update(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
}

func TestCaptionStepSendsInOrder(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.stageFiles([]string{"/x/one.pdf", "/x/two.pdf", "/x/three.pdf"})
	m.messageLines = []string{"the caption"}
	if m.composerLines() != 1 {
		t.Error("the banner line is not counted")
	}
	cmd := m.sendPendingFiles()
	if cmd == nil || !m.isUploading || m.statusMessage != "Uploading one.pdf (1 of 3)..." {
		t.Fatalf("status = %q", m.statusMessage)
	}
	if len(m.pendingFiles) != 0 || strings.Join(m.messageLines, "") != "" {
		t.Error("caption step did not clear")
	}

	// Each result starts the next upload; a failure doesn't stop the batch.
	next, ok := m.continueBatch(fileSendResult{name: "one.pdf", rest: []string{"/x/two.pdf", "/x/three.pdf"}, done: 1, total: 3})
	if !ok || next == nil || m.statusMessage != "Uploading two.pdf (2 of 3)..." {
		t.Fatalf("after 1: %q", m.statusMessage)
	}
	m.continueBatch(fileSendResult{name: "two.pdf", err: fmt.Errorf("boom"), rest: []string{"/x/three.pdf"}, done: 2, total: 3})
	if _, ok := m.continueBatch(fileSendResult{name: "three.pdf", done: 3, total: 3}); !ok {
		t.Fatal("last result not handled as a batch")
	}
	if m.isUploading || m.statusMessage != "⚠️ Sent 2 files; could not send two.pdf" {
		t.Errorf("final status = %q", m.statusMessage)
	}
	// A single file is not a batch: the normal result handling reports it.
	if _, ok := m.continueBatch(fileSendResult{total: 1}); ok {
		t.Error("single file treated as a batch")
	}
}

func TestCaptionStepEscCancels(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.stageFiles([]string{"/x/one.pdf"})
	model, _ := m.Update(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	got := model.(*Model)
	if len(got.pendingFiles) != 0 || got.step != 1 || got.statusMessage != "File send cancelled" {
		t.Errorf("Esc: pending=%v step=%d status=%q", got.pendingFiles, got.step, got.statusMessage)
	}
}
