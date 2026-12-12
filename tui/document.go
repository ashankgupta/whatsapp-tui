package tui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	documentDownload = iota
	documentOpen
)

// documentChoice is the small action chooser shown after clicking a document
// bubble. It lives in the chat body, so it adds no chrome rows.
type documentChoice struct {
	index  int
	name   string
	cursor int
}

func documentDisplayName(msg history.Message) string {
	name := singleLine(strings.TrimSpace(msg.MediaName))
	if name == "" {
		text := strings.TrimSpace(msg.Text)
		// Older rows can carry both an emoji and a bracketed label.
		text = stripLegacyMediaPrefix(stripLegacyMediaPrefix(text))
		name = singleLine(text)
	}
	switch name {
	case "", "Document", "[document]", "[file]":
		return "Document"
	default:
		return name
	}
}

// commandDoc is the keyboard fallback for clicking a document bubble. It
// opens the most recent document in the chat and then uses the same chooser.
func (m *Model) commandDoc() bubbletea.Cmd {
	if !m.requireChat("doc") {
		return nil
	}
	for i := len(m.chatMessages) - 1; i >= 0; i-- {
		if m.chatMessages[i].MediaType != "document" {
			continue
		}
		m.scrollToMessage(i)
		if !m.openDocumentChooser(i) {
			return nil
		}
		return nil
	}
	m.statusMessage = "No document in this chat"
	return nil
}

func (m *Model) openDocumentChooser(index int) bool {
	if index < 0 || index >= len(m.chatMessages) || m.chatMessages[index].MediaType != "document" {
		return false
	}
	if m.selectionActive() || m.isSending || m.isUploading || m.isSavingMedia ||
		m.isArchiving || m.openingFile {
		return false
	}
	m.docChoice = &documentChoice{
		index:  index,
		name:   documentDisplayName(m.chatMessages[index]),
		cursor: documentDownload,
	}
	m.openAfterSave = false
	m.statusMessage = ""
	return true
}

func (m *Model) closeDocumentChooser() {
	m.docChoice = nil
	m.openAfterSave = false
	m.statusMessage = ""
}

// handleDocumentChoiceKey keeps the chooser keyboard-first: arrows move, d/o
// jump straight to an action, Enter confirms, Esc dismisses. Any other key is
// swallowed so composing doesn't continue behind the modal.
func (m *Model) handleDocumentChoiceKey(msg bubbletea.KeyMsg) (bubbletea.Cmd, bool) {
	if m.docChoice == nil {
		return nil, false
	}
	switch msg.String() {
	case "up", "k", "left", "h":
		m.docChoice.cursor = documentDownload
	case "down", "j", "right", "l":
		m.docChoice.cursor = documentOpen
	case "enter":
		return m.activateDocumentChoice(), true
	case "d":
		m.docChoice.cursor = documentDownload
		return m.activateDocumentChoice(), true
	case "o":
		m.docChoice.cursor = documentOpen
		return m.activateDocumentChoice(), true
	case "esc":
		m.closeDocumentChooser()
	}
	return nil, true
}

// activateDocumentChoice clears the chooser and starts the existing async
// save path. "Open" saves first, then hands the downloaded file to the OS.
func (m *Model) activateDocumentChoice() bubbletea.Cmd {
	if m.docChoice == nil {
		return nil
	}
	choice := *m.docChoice
	if choice.index < 0 || choice.index >= len(m.chatMessages) || m.chatMessages[choice.index].MediaType != "document" {
		m.closeDocumentChooser()
		return nil
	}
	rec := m.chatMessages[choice.index]
	m.docChoice = nil
	if !fileExists(rec.MediaPath) && (len(rec.MediaRaw) == 0 || m.client == nil) {
		m.openAfterSave = false
		m.statusMessage = "❌ Document is no longer available"
		return nil
	}

	wasBottom := m.step == 1 && m.chatScroll >= m.maxChatScroll()
	m.openAfterSave = choice.cursor == documentOpen
	m.isSavingMedia = true
	if m.openAfterSave {
		m.statusMessage = "Downloading " + choice.name + "..."
	} else {
		m.statusMessage = "Saving " + choice.name + "..."
	}
	m.keepChatBottom(wasBottom)
	return m.saveMediaCmd(rec)
}

// chatBodyTopRow is the first rendered row of renderChatMessages(): the
// two-line header, optional call banner, then the leading spacer section.
func (m Model) chatBodyTopRow() int {
	rows := 2
	if m.activeCall != nil {
		rows += 2
	}
	return rows + 1
}

// documentIndexAtMouse maps a left click to the document bubble under it.
// Rows come from the same visible-line builder used to render the chat, so
// clipping, date chips and the unread divider stay in sync.
func (m Model) documentIndexAtMouse(msg bubbletea.MouseMsg) int {
	if m.step != 1 || len(m.chatMessages) == 0 || m.selectionActive() || m.docChoice != nil {
		return -1
	}
	relY := msg.Y - m.chatBodyTopRow()
	if relY < 0 {
		return -1
	}
	_, owners := m.visibleChatLines()
	if relY >= len(owners) {
		return -1
	}
	owner := owners[relY]
	if owner.message < 0 || !owner.bubble {
		return -1
	}
	if m.chatMessages[owner.message].MediaType != "document" {
		return -1
	}
	return owner.message
}

// handleDocumentChooserClick resolves a click on one of the chooser actions.
// A click anywhere else dismisses it, like a modal.
func (m *Model) handleDocumentChooserClick(msg bubbletea.MouseMsg) bubbletea.Cmd {
	if m.docChoice == nil {
		return nil
	}
	relY := msg.Y - m.chatBodyTopRow()
	lines := strings.Split(m.renderDocumentChooser(m.chatLineBudget()), "\n")
	if relY < 0 || relY >= len(lines) {
		m.closeDocumentChooser()
		return nil
	}
	plain := ansi.Strip(lines[relY])
	actions := []struct {
		label  string
		action int
	}{
		{"[d] Download to downloads/", documentDownload},
		{"[o] Open with system app", documentOpen},
	}
	for _, item := range actions {
		at := strings.Index(plain, item.label)
		if at >= 0 && msg.X >= at && msg.X < at+len(item.label) {
			m.docChoice.cursor = item.action
			return m.activateDocumentChoice()
		}
	}
	m.closeDocumentChooser()
	return nil
}

// renderDocumentChooser draws a centered card in the chat body. The action
// labels are plain text after ANSI stripping, which keeps mouse hit testing
// independent of the selected chip's background color.
func (m Model) renderDocumentChooser(budget int) string {
	if m.docChoice == nil || budget <= 0 {
		return ""
	}
	width := min(56, max(24, m.terminalWidth-6))
	innerWidth := max(12, width-6)
	lines := []string{
		titleStyle.Render("Document"),
		mutedStyle.Render(truncate(m.docChoice.name, innerWidth)),
		"",
		docOption("[d] Download to downloads/", m.docChoice.cursor == documentDownload),
		docOption("[o] Open with system app", m.docChoice.cursor == documentOpen),
		mutedStyle.Render("↑↓  Choose   Enter  Confirm   Esc  Cancel"),
	}
	card := docCardStyle.Width(innerWidth).Render(strings.Join(lines, "\n"))
	placed := strings.Split(lipgloss.Place(m.terminalWidth, budget, lipgloss.Center, lipgloss.Center, card), "\n")
	if len(placed) > budget {
		// A very short terminal can hold fewer rows than the card. Keep the
		// action lines rather than the title so the chooser stays usable, and
		// never let it add rows to the chat body.
		start := len(placed) - budget - 2 // drop the card's lower padding first
		if start < 0 {
			start = 0
		}
		placed = placed[start : start+budget]
	}
	return strings.Join(placed, "\n")
}

func docOption(label string, selected bool) string {
	if selected {
		return docOptionSelectedStyle.Render(label)
	}
	return docOptionStyle.Render(label)
}

// openSavedDocument keeps the status band busy while the OS opens the copy
// we just downloaded.
func (m *Model) openSavedDocument(path string) bubbletea.Cmd {
	m.openAfterSave = false
	m.openingFile = true
	m.statusMessage = "Opening " + filepath.Base(path) + "..."
	return openFileCmd(path)
}

// openFileResult is delivered after the OS tries to open a saved file.
type openFileResult struct {
	path string
	err  error
}

// openFileCmd uses the same platform launcher as /open, but with a local path.
func openFileCmd(path string) bubbletea.Cmd {
	return func() bubbletea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := openURLCommand(ctx, path).Run(); err != nil {
			return openFileResult{path: path, err: err}
		}
		return openFileResult{path: path}
	}
}
