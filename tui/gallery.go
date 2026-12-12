package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"go.mau.fi/whatsmeow/proto/waE2E"
	_ "golang.org/x/image/webp" // stickers are WebP
	"google.golang.org/protobuf/proto"
)

// /media: a gallery of everything shared in the open chat, newest first.
// Photos, videos and stickers are a grid of thumbnails; documents and audio
// are lists. It is drawn in place of renderChatMessages() like the file
// picker and returns exactly chatLineBudget() rows. Open and download reuse
// saveMediaCmd, so the progress bar and status band work as elsewhere.

const (
	galleryMedia = iota
	galleryDocs
	galleryAudio
	galleryTabs

	galleryTileCols  = 16 // thumbnail width in cells
	galleryTileRows  = 7  // thumbnail height in cells
	galleryTileGap   = 2
	galleryTileLines = galleryTileRows + 2 // thumbnail, label, gap
	galleryChrome    = 2                   // tabs line, blank
)

var (
	gallerySurface       = lipgloss.NewStyle().Background(colorSurface).Foreground(colorTextTertiary)
	galleryLabelSelected = lipgloss.NewStyle().Background(colorAccent).Foreground(colorOnAccent).Bold(true)
)

var galleryTabNames = [galleryTabs]string{"Media", "Docs", "Audio"}

type gallery struct {
	tab    int
	items  [galleryTabs][]history.Message
	cursor [galleryTabs]int
	scroll [galleryTabs]int // first visible grid row or list row
	thumbs map[string]string
	last   int // index of the last clicked item, for click-again-to-open
}

type galleryThumbsMsg struct {
	chat   string
	thumbs map[string]string
}

func galleryTabOf(msg history.Message) int {
	switch msg.MediaType {
	case "image", "video", "sticker":
		return galleryMedia
	case "document":
		if playKind(msg) == "video" {
			return galleryMedia
		}
		if playKind(msg) == "audio" {
			return galleryAudio
		}
		return galleryDocs
	case "audio":
		return galleryAudio
	}
	return -1
}

func (m *Model) commandMedia() bubbletea.Cmd {
	if !m.requireChat("media") {
		return nil
	}
	if m.store == nil {
		m.statusMessage = "❌ There is no history to browse"
		return nil
	}
	all, err := m.store.AllMessages(m.activeChat)
	if err != nil {
		m.statusMessage = "❌ Could not read the chat: " + err.Error()
		return nil
	}
	g := &gallery{thumbs: map[string]string{}, last: -1}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Text == history.DeletedText {
			continue
		}
		if tab := galleryTabOf(all[i]); tab >= 0 {
			g.items[tab] = append(g.items[tab], all[i])
		}
	}
	if len(g.items[galleryMedia])+len(g.items[galleryDocs])+len(g.items[galleryAudio]) == 0 {
		m.statusMessage = "⚠️ No photos, videos, documents or audio in this chat yet"
		return nil
	}
	for g.tab < galleryTabs-1 && len(g.items[g.tab]) == 0 {
		g.tab++
	}
	m.gallery = g
	m.statusMessage = ""
	return galleryThumbsCmd(m.activeChat, g.items[galleryMedia])
}

// galleryThumbsCmd writes the JPEG thumbnails carried inside media messages
// that have no usable file, so tiles show something before any download.
func galleryThumbsCmd(chat string, items []history.Message) bubbletea.Cmd {
	type job struct {
		id  string
		raw []byte
	}
	var jobs []job
	for _, msg := range items {
		if msg.WaID != "" && len(msg.MediaRaw) > 0 && !(previewable(msg) && fileExists(msg.MediaPath)) {
			jobs = append(jobs, job{msg.WaID, msg.MediaRaw})
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	return func() bubbletea.Msg {
		thumbs := map[string]string{}
		for _, j := range jobs {
			path := filepath.Join(mediaDir, safeFileName(j.id)+"-thumb.jpg")
			if fileExists(path) {
				thumbs[j.id] = path
				continue
			}
			var raw waE2E.Message
			if proto.Unmarshal(j.raw, &raw) != nil {
				continue
			}
			var data []byte
			switch {
			case raw.GetImageMessage() != nil:
				data = raw.GetImageMessage().GetJPEGThumbnail()
			case raw.GetVideoMessage() != nil:
				data = raw.GetVideoMessage().GetJPEGThumbnail()
			case raw.GetDocumentMessage() != nil:
				data = raw.GetDocumentMessage().GetJPEGThumbnail()
			}
			if len(data) == 0 || os.MkdirAll(mediaDir, 0o755) != nil || os.WriteFile(path, data, 0o644) != nil {
				continue
			}
			thumbs[j.id] = path
		}
		return galleryThumbsMsg{chat: chat, thumbs: thumbs}
	}
}

// previewable reports whether the message's own file is a still image.
func previewable(msg history.Message) bool {
	return msg.MediaType == "image" || msg.MediaType == "sticker"
}

func (m *Model) handleGalleryThumbs(msg galleryThumbsMsg) {
	if m.gallery == nil || msg.chat != m.activeChat {
		return
	}
	for id, path := range msg.thumbs {
		m.gallery.thumbs[id] = path
	}
}

// gallerySaved updates the gallery's copy after a download finished.
func (m *Model) gallerySaved(waID, path string) {
	if m.gallery == nil || waID == "" || path == "" {
		return
	}
	for t := range m.gallery.items {
		for i := range m.gallery.items[t] {
			if m.gallery.items[t][i].WaID == waID {
				m.gallery.items[t][i].MediaPath = path
			}
		}
	}
}

func (m *Model) closeGallery() {
	m.gallery = nil
}

// galleryCols is how many tiles fit across.
func (m Model) galleryCols() int {
	return max(1, (m.paneWidth()-2+galleryTileGap)/(galleryTileCols+galleryTileGap))
}

// galleryPageRows is how many grid rows (or list rows) fit on screen.
func (m Model) galleryPageRows() int {
	space := max(1, m.chatLineBudget()-galleryChrome)
	if m.gallery != nil && m.gallery.tab == galleryMedia {
		return max(1, space/galleryTileLines)
	}
	return space
}

func (m *Model) galleryKeep() {
	g := m.gallery
	n := len(g.items[g.tab])
	g.cursor[g.tab] = max(0, min(g.cursor[g.tab], n-1))
	row := g.cursor[g.tab]
	if g.tab == galleryMedia {
		row /= m.galleryCols()
	}
	page := m.galleryPageRows()
	if row < g.scroll[g.tab] {
		g.scroll[g.tab] = row
	}
	if row >= g.scroll[g.tab]+page {
		g.scroll[g.tab] = row - page + 1
	}
	g.scroll[g.tab] = max(0, g.scroll[g.tab])
}

func (m *Model) gallerySelected() (history.Message, bool) {
	g := m.gallery
	items := g.items[g.tab]
	if len(items) == 0 {
		return history.Message{}, false
	}
	return items[max(0, min(g.cursor[g.tab], len(items)-1))], true
}

func (m *Model) handleGalleryKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	g := m.gallery
	step := 1
	if g.tab == galleryMedia {
		step = m.galleryCols()
	}
	page := m.galleryPageRows() * step
	switch msg.String() {
	case "esc", "q":
		m.closeGallery()
		return nil
	case "tab", "]":
		g.tab = (g.tab + 1) % galleryTabs
	case "shift+tab", "[":
		g.tab = (g.tab + galleryTabs - 1) % galleryTabs
	case "left", "h":
		if g.tab == galleryMedia {
			g.cursor[g.tab]--
		}
	case "right", "l":
		if g.tab == galleryMedia {
			g.cursor[g.tab]++
		}
	case "up", "k":
		if g.cursor[g.tab]-step >= 0 {
			g.cursor[g.tab] -= step
		}
	case "down", "j":
		if g.cursor[g.tab]+step < len(g.items[g.tab]) {
			g.cursor[g.tab] += step
		} else if g.tab == galleryMedia && g.cursor[g.tab]/step < (len(g.items[g.tab])-1)/step {
			g.cursor[g.tab] = len(g.items[g.tab]) - 1 // last, shorter row
		}
	case "pgup":
		g.cursor[g.tab] -= page
	case "pgdown":
		g.cursor[g.tab] += page
	case "home":
		g.cursor[g.tab] = 0
	case "end":
		g.cursor[g.tab] = len(g.items[g.tab]) - 1
	case "enter", "o":
		return m.galleryFetch(true)
	case "d":
		return m.galleryFetch(false)
	case "g":
		m.galleryShowInChat()
		return nil
	}
	m.galleryKeep()
	return nil
}

// galleryFetch downloads the selected item to downloads/, then opens it
// when open is true. The gallery stays open.
func (m *Model) galleryFetch(open bool) bubbletea.Cmd {
	rec, ok := m.gallerySelected()
	if !ok {
		return nil
	}
	if m.isSavingMedia {
		m.statusMessage = "Please wait for the current download to finish"
		return nil
	}
	if !fileExists(rec.MediaPath) && (len(rec.MediaRaw) == 0 || m.client == nil) {
		m.statusMessage = "❌ This file is no longer available"
		return nil
	}
	name := transferName(rec)
	m.openAfterSave = open
	m.isSavingMedia = true
	if open {
		m.statusMessage = "Opening " + name + "..."
	} else {
		m.statusMessage = "Saving " + name + "..."
	}
	return m.saveMediaCmd(rec)
}

// galleryShowInChat closes the gallery and scrolls to the message.
func (m *Model) galleryShowInChat() {
	rec, ok := m.gallerySelected()
	if !ok {
		return
	}
	m.closeGallery()
	m.loadHistoryFor(func(msg history.Message) bool { return msg.WaID == rec.WaID })
	for i := range m.chatMessages {
		if m.chatMessages[i].WaID == rec.WaID {
			m.scrollToMessage(i)
			return
		}
	}
	m.statusMessage = "⚠️ That message is too far back to show"
}

// galleryIndexAt maps a mouse position to an item index, or -1.
func (m Model) galleryIndexAt(x, y int) int {
	g := m.gallery
	row := y - m.chatBodyTopRow() - galleryChrome
	if row < 0 {
		return -1
	}
	if g.tab != galleryMedia {
		i := g.scroll[g.tab] + row
		if i < len(g.items[g.tab]) {
			return i
		}
		return -1
	}
	if row%galleryTileLines >= galleryTileLines-1 {
		return -1 // the gap between rows
	}
	col := (x - 1) / (galleryTileCols + galleryTileGap)
	if x < 1 || col >= m.galleryCols() || (x-1)%(galleryTileCols+galleryTileGap) >= galleryTileCols {
		return -1
	}
	i := (g.scroll[g.tab]+row/galleryTileLines)*m.galleryCols() + col
	if i < len(g.items[g.tab]) {
		return i
	}
	return -1
}

func (m *Model) handleGalleryMouse(msg bubbletea.MouseMsg) bubbletea.Cmd {
	g := m.gallery
	switch {
	case msg.Button == bubbletea.MouseButtonWheelUp:
		return m.handleGalleryKey(bubbletea.KeyMsg{Type: bubbletea.KeyUp})
	case msg.Button == bubbletea.MouseButtonWheelDown:
		return m.handleGalleryKey(bubbletea.KeyMsg{Type: bubbletea.KeyDown})
	case msg.Button == bubbletea.MouseButtonLeft && msg.Action == bubbletea.MouseActionPress:
		if msg.Y == m.chatBodyTopRow() {
			if tab := m.galleryTabAt(msg.X); tab >= 0 {
				g.tab = tab
			}
			return nil
		}
		i := m.galleryIndexAt(msg.X, msg.Y)
		if i < 0 {
			return nil
		}
		if i == g.cursor[g.tab] && i == g.last {
			g.last = -1
			return m.galleryFetch(true)
		}
		g.cursor[g.tab], g.last = i, i
		m.galleryKeep()
	}
	return nil
}

// galleryTabLabels returns each tab's label as drawn.
func (m Model) galleryTabLabels() [galleryTabs]string {
	var labels [galleryTabs]string
	for t := range labels {
		labels[t] = fmt.Sprintf(" %s %d ", galleryTabNames[t], len(m.gallery.items[t]))
	}
	return labels
}

func (m Model) galleryTabAt(x int) int {
	col := 1
	for t, label := range m.galleryTabLabels() {
		w := lipgloss.Width(label)
		if x >= col && x < col+w {
			return t
		}
		col += w + 1
	}
	return -1
}

// renderGallery draws exactly budget rows.
func (m Model) renderGallery(budget int) string {
	g := m.gallery
	width := m.paneWidth()
	var tabs strings.Builder
	tabs.WriteString(" ")
	for t, label := range m.galleryTabLabels() {
		if t == g.tab {
			tabs.WriteString(docOptionSelectedStyle.Render(label))
		} else {
			tabs.WriteString(mutedStyle.Render(label))
		}
		tabs.WriteString(" ")
	}
	lines := []string{ansi.Truncate(tabs.String(), width, ""), ""}

	items := g.items[g.tab]
	switch {
	case len(items) == 0:
		lines = append(lines, " "+mutedStyle.Render("Nothing here yet"))
	case g.tab == galleryMedia:
		lines = append(lines, m.renderGalleryGrid(items, budget-galleryChrome)...)
	default:
		for i := g.scroll[g.tab]; i < len(items) && len(lines) < budget; i++ {
			lines = append(lines, m.renderGalleryRow(items[i], i == g.cursor[g.tab], width))
		}
	}
	for len(lines) < budget {
		lines = append(lines, "")
	}
	return strings.Join(lines[:budget], "\n")
}

func (m Model) renderGalleryGrid(items []history.Message, space int) []string {
	g := m.gallery
	cols := m.galleryCols()
	var out []string
	for row := g.scroll[g.tab]; row*cols < len(items) && len(out)+galleryTileLines-1 <= space; row++ {
		tileLines := make([]string, galleryTileRows+1)
		for c := 0; c < cols; c++ {
			i := row*cols + c
			if i >= len(items) {
				break
			}
			tile := m.renderGalleryTile(items[i], i == g.cursor[g.tab])
			for r := range tileLines {
				if c == 0 {
					tileLines[r] = " "
				} else {
					tileLines[r] += strings.Repeat(" ", galleryTileGap)
				}
				tileLines[r] += tile[r]
			}
		}
		out = append(out, tileLines...)
		if len(out) < space {
			out = append(out, "")
		}
	}
	return out
}

// renderGalleryTile returns galleryTileRows thumbnail rows plus a label row,
// each exactly galleryTileCols wide.
func (m Model) renderGalleryTile(msg history.Message, selected bool) []string {
	path := ""
	switch {
	case previewable(msg) && fileExists(msg.MediaPath):
		path = msg.MediaPath
	case m.gallery.thumbs[msg.WaID] != "":
		path = m.gallery.thumbs[msg.WaID]
	}
	var rows []string
	if path != "" {
		if preview, err := m.imagePreview(path, galleryTileCols, galleryTileRows); err == nil {
			rows = strings.Split(preview, "\n")
		}
	}
	kind := strings.Trim(strings.Fields(messageMediaLabel(msg) + " ")[0], "[]")
	if rows == nil {
		blank := gallerySurface.Render(strings.Repeat(" ", galleryTileCols))
		for r := 0; r < galleryTileRows; r++ {
			rows = append(rows, blank)
		}
		rows[galleryTileRows/2] = gallerySurface.Render(centerText(kind, galleryTileCols))
	}
	// Center a narrower picture and fill short ones, so tiles line up.
	for r := range rows {
		if w := ansi.StringWidth(rows[r]); w < galleryTileCols {
			left := (galleryTileCols - w) / 2
			rows[r] = strings.Repeat(" ", left) + rows[r] + strings.Repeat(" ", galleryTileCols-w-left)
		}
	}
	for len(rows) < galleryTileRows {
		rows = append(rows, strings.Repeat(" ", galleryTileCols))
	}
	rows = rows[:galleryTileRows]

	label := galleryDate(msg.Timestamp)
	if msg.MediaType == "video" || playKind(msg) == "video" {
		label = "▶ " + label
	} else if msg.MediaType == "sticker" {
		label = "sticker · " + label
	}
	label = centerText(truncate(label, galleryTileCols), galleryTileCols)
	if selected {
		label = galleryLabelSelected.Render(label)
	} else {
		label = mutedStyle.Render(label)
	}
	return append(rows, label)
}

func (m Model) renderGalleryRow(msg history.Message, selected bool, width int) string {
	bar := " "
	if selected {
		bar = selectionMarkerStyle.Render("▌")
	}
	name := singleLine(messageMediaLabel(msg))
	name = strings.TrimPrefix(strings.TrimPrefix(name, "[file] "), "[audio] ")
	if name == "" {
		name = transferName(msg)
	}
	who := "You"
	if !msg.FromMe {
		who = m.senderName(msg)
	}
	meta := who + " · " + galleryDate(msg.Timestamp)
	if fileExists(msg.MediaPath) {
		meta = "saved · " + meta
	}
	metaStyle, base := mutedStyle, normalStyle
	if selected {
		metaStyle, base = secondaryStyle, titleStyle
	}
	right := metaStyle.Render(truncate(meta, max(10, width/2))) + " "
	nameWidth := max(4, width-4-lipgloss.Width(right))
	line := padBetween(bar+" "+base.Render(truncate(name, nameWidth)), right, width)
	if selected {
		line = withBackground(line, colorSelected, width)
	}
	return line
}

func galleryDate(t time.Time) string {
	if t.Year() != time.Now().Year() {
		return t.Format("2 Jan 2006")
	}
	return t.Format("2 Jan")
}

func centerText(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	left := (width - w) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", width-w-left)
}
