package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Choosing files (the browser, /file <path> or /paste) no longer sends at
// once: the files wait in m.pendingFiles and the composer becomes the
// caption box, with a banner on the composer banner line (counted by
// composerLines). Enter uploads them one after another; the caption goes on
// the first file, as WhatsApp does. Esc puts the files back.

// stageFiles closes the browser and waits for a caption.
func (m *Model) stageFiles(paths []string) {
	if m.filePick != nil {
		m.closeFilePicker()
	}
	m.pendingFiles = append([]string(nil), paths...)
	if len(paths) > 0 {
		m.lastPickDir = filepath.Dir(paths[len(paths)-1])
	}
	m.statusMessage = ""
	m.chatScroll = m.maxChatScroll()
}

func (m *Model) cancelPendingFiles() {
	m.pendingFiles = nil
	m.statusMessage = "File send cancelled"
	m.chatScroll = m.maxChatScroll()
}

// sendPendingFiles uploads the staged files with the composer as caption.
func (m *Model) sendPendingFiles() bubbletea.Cmd {
	if m.isSending || m.isUploading {
		m.statusMessage = "Please wait for the current send to finish"
		return nil
	}
	paths := m.pendingFiles
	caption := strings.TrimSpace(strings.Join(m.messageLines, "\n"))
	if strings.HasPrefix(caption, "//") {
		caption = caption[1:]
	}
	m.pendingFiles = nil
	m.messageLines = []string{""}
	m.currentLine = 0
	m.batchSent, m.batchFailed = 0, nil
	m.chatScroll = m.maxChatScroll()
	return m.sendBatchCmd(paths, 0, len(paths), caption)
}

// sendBatchCmd uploads paths[0]; its result carries the rest.
func (m *Model) sendBatchCmd(paths []string, done, total int, caption string) bubbletea.Cmd {
	if len(paths) == 0 {
		return nil
	}
	path, rest := paths[0], paths[1:]
	label := filepath.Base(path)
	if total > 1 {
		label = fmt.Sprintf("%s (%d of %d)", label, done+1, total)
	}
	m.isUploading = true
	m.statusMessage = "Uploading " + label + "..."
	client, chat := m.client, m.activeChat
	mentions := m.captionMentions(caption)
	text := m.expandMentions(caption)
	return trackTransfer("Uploading", label, func(ctx context.Context) bubbletea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		res := sendFileAs(ctx, client, chat, path, text, "", mentionContext(mentions))
		res.rest, res.done, res.total = rest, done+1, total
		res.name = filepath.Base(path)
		return res
	})
}

// continueBatch runs after each upload: it sends the next file or reports
// the batch. ok is false when there was nothing more to do.
func (m *Model) continueBatch(res fileSendResult) (bubbletea.Cmd, bool) {
	if res.total <= 1 {
		return nil, false
	}
	if res.err != nil {
		m.batchFailed = append(m.batchFailed, res.name)
	} else {
		m.batchSent++
	}
	if len(res.rest) > 0 {
		return m.sendBatchCmd(res.rest, res.done, res.total, ""), true
	}
	m.isUploading = false
	switch {
	case len(m.batchFailed) == 0:
		m.statusMessage = fmt.Sprintf("✅ Sent %s", countOf(m.batchSent, "file"))
	case m.batchSent == 0:
		m.statusMessage = "❌ Could not send " + strings.Join(m.batchFailed, ", ")
	default:
		m.statusMessage = fmt.Sprintf("⚠️ Sent %s; could not send %s", countOf(m.batchSent, "file"), strings.Join(m.batchFailed, ", "))
	}
	return nil, true
}

// renderPendingBanner is the composer banner while files wait for a caption.
func (m Model) renderPendingBanner() string {
	width := max(10, m.terminalWidth-2)
	what := filepath.Base(m.pendingFiles[0])
	if n := len(m.pendingFiles); n > 1 {
		what = fmt.Sprintf("%s and %d more", what, n-1)
	}
	tail := "  ·  type a caption  ·  Enter send  ·  Esc cancel"
	head := "📎 Sending "
	room := max(4, width-lipgloss.Width(head)-lipgloss.Width(tail)-1)
	line := " " + accentBoldStyle.Render(head+truncate(what, room)) + mutedStyle.Render(tail)
	return truncate(line, width+1)
}

// pickerToggleMark marks or unmarks the highlighted file in the browser.
func (m *Model) pickerToggleMark() {
	p := m.filePick
	rows := p.visible(strings.TrimSpace(m.attachInput))
	if p.cursor < 0 || p.cursor >= len(rows) || rows[p.cursor].isDir {
		return
	}
	path := filepath.Join(p.dir, rows[p.cursor].name)
	for i, marked := range p.marked {
		if marked == path {
			p.marked = append(p.marked[:i], p.marked[i+1:]...)
			p.cursor++
			return
		}
	}
	p.marked = append(p.marked, path)
	p.cursor++
}

func (p *filePicker) isMarked(path string) bool {
	for _, marked := range p.marked {
		if marked == path {
			return true
		}
	}
	return false
}
