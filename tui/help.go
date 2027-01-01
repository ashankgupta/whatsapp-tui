package tui

import (
	"fmt"
	"strings"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Command help. /help opens a card over whatever screen is showing (it is
// composited onto the finished frame, so no layout budget changes) listing
// every command with what it does. Typing filters, Enter runs the command,
// or puts it in the input box when it needs words after it. In a chat,
// typing "/" in the composer also shows matching commands above it.

type commandDoc struct {
	name  string
	args  string // shown after the name; "" for none
	desc  string
	group string
	where string // "chat", "contacts" or "" for anywhere
	needs bool   // the arguments are required: Enter inserts instead of running
}

// commandDocs is the help text for every command in commandNames, grouped.
var commandDocs = []commandDoc{
	{name: "act", desc: "Pick a message: reply, forward, copy, star, info, edit or delete", group: "Messages", where: "chat"},
	{name: "react", desc: "React to a message with an emoji", group: "Messages", where: "chat"},
	{name: "find", args: "words", desc: "Search this chat; ↑↓ move between matches", group: "Messages", where: "chat", needs: true},
	{name: "starred", desc: "Walk the starred messages of this chat", group: "Messages", where: "chat"},
	{name: "later", args: "[message]", desc: "Schedule a message, or open Scheduled messages", group: "Messages"},
	{name: "poll", args: "Question | a | b", desc: "Send a poll (-m first allows several answers)", group: "Messages", where: "chat", needs: true},
	{name: "emoji", desc: "Open the emoji picker (also Ctrl+E)", group: "Messages", where: "chat"},
	{name: "editor", args: "[text]", desc: "Write the message in $VISUAL or $EDITOR (Ctrl+X keeps the typed text)", group: "Messages", where: "chat"},

	{name: "file", args: "[path]", desc: "Send files: browse, Tab marks several, then add a caption", group: "Files and media", where: "chat"},
	{name: "paste", desc: "Send the screenshot or files on the clipboard", group: "Files and media", where: "chat"},
	{name: "voice", desc: "Record a voice message", group: "Files and media", where: "chat"},
	{name: "media", desc: "Gallery of this chat's photos, videos, documents and audio", group: "Files and media", where: "chat"},
	{name: "play", desc: "Play a voice message or video (again to stop)", group: "Files and media", where: "chat"},
	{name: "save", desc: "Save a photo, video or file to downloads/", group: "Files and media", where: "chat"},
	{name: "doc", desc: "Download or open the newest document", group: "Files and media", where: "chat"},
	{name: "export", args: "[txt]", desc: "Write the whole chat to downloads/ (Markdown or text)", group: "Files and media", where: "chat"},

	{name: "info", desc: "Chat or group info: members, admins, starred count", group: "This chat", where: "chat"},
	{name: "mute", args: "[8h|1w|always|off]", desc: "Mute notifications (8 hours by default)", group: "This chat", where: "chat"},
	{name: "unmute", desc: "Turn notifications back on", group: "This chat", where: "chat"},
	{name: "pin", desc: "Pin or unpin this chat at the top of Recent chats", group: "This chat", where: "chat"},
	{name: "open", desc: "Open the chat in WhatsApp Desktop or Web", group: "This chat"},

	{name: "name", desc: "Add or rename the contact", group: "Contacts and app"},
	{name: "new", args: "[number]", desc: "Add a new contact", group: "Contacts and app"},
	{name: "delete", desc: "Delete the selected contact", group: "Contacts and app", where: "contacts"},
	{name: "recents", desc: "Show recent chats", group: "Contacts and app"},
	{name: "help", desc: "Show this list", group: "Contacts and app"},
}

func (d commandDoc) usage() string {
	if d.args == "" {
		return "/" + d.name
	}
	return "/" + d.name + " " + d.args
}

// availableOn reports whether the command works on screen step.
func (d commandDoc) availableOn(step int) bool {
	switch d.where {
	case "chat":
		return step == 1
	case "contacts":
		return step == 0
	}
	return true
}

func (d commandDoc) whereLabel() string {
	switch d.where {
	case "chat":
		return "in a chat"
	case "contacts":
		return "on Contacts"
	}
	return ""
}

// matchCommands returns the commands for a query: name prefix first, then
// name or description containing it.
func matchCommands(query string) []commandDoc {
	q := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(query, "/")))
	if q == "" {
		return commandDocs
	}
	var first, rest []commandDoc
	for _, d := range commandDocs {
		switch {
		case strings.HasPrefix(d.name, q):
			first = append(first, d)
		case strings.Contains(d.name, q) || len(q) >= 3 && strings.Contains(strings.ToLower(d.desc), q):
			rest = append(rest, d)
		}
	}
	return append(first, rest...)
}

// --- /help card ---

type helpState struct {
	query  string
	cursor int
	scroll int
}

func (m *Model) openHelp() {
	m.help = &helpState{}
	m.statusMessage = ""
}

// helpRows are the card's body lines: group titles (no query) and commands.
// index maps each line to its command in list, or -1 for a title.
func (m Model) helpRows(width int) (lines []string, index []int, list []commandDoc) {
	list = matchCommands(m.help.query)
	group := ""
	usageWidth := 0
	for _, d := range list {
		usageWidth = max(usageWidth, lipgloss.Width(d.usage()))
	}
	usageWidth = min(usageWidth, max(10, width/2))
	for i, d := range list {
		if m.help.query == "" && d.group != group {
			if group != "" {
				lines, index = append(lines, ""), append(index, -1)
			}
			group = d.group
			lines, index = append(lines, accentBoldStyle.Render(strings.ToUpper(group))), append(index, -1)
		}
		lines = append(lines, m.helpRow(d, i == m.help.cursor, usageWidth, width))
		index = append(index, i)
	}
	return lines, index, list
}

func (m Model) helpRow(d commandDoc, selected bool, usageWidth, width int) string {
	available := d.availableOn(m.step)
	usage := padRight(truncate(d.usage(), usageWidth), usageWidth)
	room := max(4, width-usageWidth-4)
	desc := truncate(d.desc, room)
	if !available {
		// Keep the "where" note whole; shorten the description instead.
		tag := " · " + d.whereLabel()
		desc = truncate(d.desc, max(4, room-lipgloss.Width(tag))) + tag
	}
	nameStyle, descStyle := accentStyle, secondaryStyle
	if !available {
		nameStyle, descStyle = mutedStyle, mutedStyle
	}
	bar := " "
	if selected {
		bar = selectionMarkerStyle.Render("▌")
		nameStyle = nameStyle.Bold(true)
		if available {
			descStyle = titleStyle
		}
	}
	return bar + " " + nameStyle.Render(usage) + "  " + descStyle.Render(desc)
}

// helpCardSize is the card's outer width and the body rows that fit.
func (m Model) helpCardSize() (width, bodyRows int) {
	width = min(84, max(30, m.terminalWidth-4))
	// border 2 + padding 2 + title, search, blank, blank, footer = 9
	bodyRows = max(3, m.terminalHeight-4-9)
	return width, bodyRows
}

func (m *Model) helpKeep(index []int) {
	_, rows := m.helpCardSize()
	at := 0
	for i, idx := range index {
		if idx == m.help.cursor {
			at = i
		}
	}
	if at < m.help.scroll {
		m.help.scroll = at
		// Keep the group title above the first command of a group in view.
		if at > 0 && index[at-1] == -1 {
			m.help.scroll = at - 1
		}
	}
	if at >= m.help.scroll+rows {
		m.help.scroll = at - rows + 1
	}
	m.help.scroll = max(0, min(m.help.scroll, max(0, len(index)-rows)))
}

func (m *Model) handleHelpKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	h := m.help
	width, _ := m.helpCardSize()
	_, _, list := m.helpRows(width - 10)
	switch msg.Type {
	case bubbletea.KeyEsc:
		if h.query != "" {
			h.query, h.cursor, h.scroll = "", 0, 0
			return nil
		}
		m.help = nil
		return nil
	case bubbletea.KeyUp, bubbletea.KeyShiftTab:
		h.cursor--
	case bubbletea.KeyDown, bubbletea.KeyTab:
		h.cursor++
	case bubbletea.KeyPgUp:
		h.cursor -= 8
	case bubbletea.KeyPgDown:
		h.cursor += 8
	case bubbletea.KeyHome:
		h.cursor = 0
	case bubbletea.KeyEnd:
		h.cursor = len(list) - 1
	case bubbletea.KeyBackspace:
		if h.query != "" {
			h.query = dropLastGrapheme(h.query)
			h.cursor, h.scroll = 0, 0
		}
	case bubbletea.KeyCtrlU:
		h.query, h.cursor, h.scroll = "", 0, 0
	case bubbletea.KeyRunes, bubbletea.KeySpace:
		text := typedText(msg.Runes)
		if msg.Type == bubbletea.KeySpace {
			text = " "
		}
		if h.query == "" && text == "?" {
			m.help = nil // ? toggles the card
			return nil
		}
		h.query += text
		h.cursor, h.scroll = 0, 0
	case bubbletea.KeyEnter:
		if len(list) == 0 {
			return nil
		}
		d := list[max(0, min(h.cursor, len(list)-1))]
		m.help = nil
		return m.useCommand(d)
	}
	_, index, list := m.helpRows(width - 10)
	h.cursor = max(0, min(h.cursor, len(list)-1))
	m.helpKeep(index)
	return nil
}

// useCommand runs a command, or puts "/name " in the input box when it
// needs words after it.
func (m *Model) useCommand(d commandDoc) bubbletea.Cmd {
	if !d.availableOn(m.step) {
		m.statusMessage = "⚠️ /" + d.name + " works " + d.whereLabel()
		return nil
	}
	if d.needs {
		m.setCommandInput("/" + d.name + " ")
		return nil
	}
	cmd, _ := m.runCommand("/" + d.name)
	return cmd
}

// setCommandInput puts text in the input box of the current screen.
func (m *Model) setCommandInput(text string) {
	switch m.step {
	case 0:
		m.searchQuery = text
		m.filterContacts()
	case 1:
		m.messageLines = []string{text}
		m.currentLine, m.cursorPos = 0, len([]rune(text))
	case 3:
		m.chatSearching = true
		m.chatSearch = text
	}
}

// overlayHelp composites the help card onto a finished frame.
func (m Model) overlayHelp(view string) string {
	width, rows := m.helpCardSize()
	inner := width - 10 // the text area: border 2, padding 4, and docCardStyle.Width includes the padding
	lines, index, list := m.helpRows(inner)
	scroll := max(0, min(m.help.scroll, max(0, len(lines)-rows)))
	end := min(len(lines), scroll+rows)

	count := fmt.Sprintf("%d commands", len(list))
	if m.help.query != "" {
		count = fmt.Sprintf("%d of %d", len(list), len(commandDocs))
	}
	title := padBetween(titleStyle.Render("Commands"), mutedStyle.Render(count), inner)
	search := mutedStyle.Render("Search  ") + m.help.query + "▏"
	if m.help.query == "" {
		search = mutedStyle.Render("Search  ") + "▏" + mutedStyle.Render("type to filter, e.g. file, mute, photo")
	}
	body := []string{title, ansi.Truncate(search, inner, "…"), ""}
	if len(list) == 0 {
		body = append(body, mutedStyle.Render("No command matches"))
	}
	for _, line := range lines[scroll:end] {
		body = append(body, ansi.Truncate(line, inner, "…"))
	}
	for len(body) < rows+3 && len(lines) > rows {
		body = append(body, "") // keep the card's height steady while scrolling
	}
	hint := "↑↓  Select  •  Enter  Run  •  Type  Filter  •  Esc  Close"
	if len(list) > 0 && list[max(0, min(m.help.cursor, len(list)-1))].needs {
		hint = "↑↓  Select  •  Enter  Type it  •  Type  Filter  •  Esc  Close"
	}
	if len(lines) > rows {
		hint += fmt.Sprintf("  •  %d–%d of %d", scroll+1, end, len(lines))
	}
	body = append(body, "", mutedStyle.Render(ansi.Truncate(hint, inner, "…")))
	_ = index
	card := docCardStyle.Width(inner + 4).Render(strings.Join(body, "\n"))
	return compositeCenter(view, card, m.terminalWidth, m.terminalHeight)
}

// compositeCenter draws card over the middle of view, keeping the frame's
// line count and the text on either side of the card.
func compositeCenter(view, card string, width, height int) string {
	lines := strings.Split(view, "\n")
	cardLines := strings.Split(card, "\n")
	cw := lipgloss.Width(cardLines[0])
	top := max(0, (min(height, len(lines))-len(cardLines))/2)
	left := max(0, (width-cw)/2)
	for i, cl := range cardLines {
		row := top + i
		if row >= len(lines) {
			break
		}
		line := lines[row]
		lw := ansi.StringWidth(line)
		leftPart := ansi.Truncate(line, left, "")
		if pad := left - ansi.StringWidth(leftPart); pad > 0 {
			leftPart += strings.Repeat(" ", pad)
		}
		rightPart := ""
		if lw > left+cw {
			rightPart = ansi.TruncateLeft(line, left+cw, "")
		}
		lines[row] = leftPart + "\x1b[0m" + cl + "\x1b[0m" + rightPart
	}
	return strings.Join(lines, "\n")
}

// --- suggestions while typing "/" in the composer ---

type slashState struct {
	cursor int
	hidden string // the text Esc hid the list for
}

// slashQuery is the command being typed: a single line starting with "/"
// (not "//") with no space yet.
func (m Model) slashQuery() (string, bool) {
	if m.step != 1 || len(m.messageLines) != 1 {
		return "", false
	}
	text := m.messageLines[0]
	if !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") || strings.ContainsAny(text, " \t") {
		return "", false
	}
	if m.slash.hidden == text {
		return "", false
	}
	return text, true
}

func (m Model) slashCandidates() []commandDoc {
	query, ok := m.slashQuery()
	if !ok {
		return nil
	}
	var out []commandDoc
	for _, d := range matchCommands(query) {
		if d.availableOn(m.step) {
			out = append(out, d)
		}
	}
	// The exact command typed in full needs no list.
	if len(out) == 1 && "/"+out[0].name == query {
		return nil
	}
	return out
}

// handleSlashKey handles keys while suggestions show; false lets the key
// through to the composer.
func (m *Model) handleSlashKey(msg bubbletea.KeyMsg) bool {
	list := m.slashCandidates()
	if len(list) == 0 {
		return false
	}
	cur := max(0, min(m.slash.cursor, len(list)-1))
	switch msg.Type {
	case bubbletea.KeyUp:
		m.slash.cursor = max(0, cur-1)
	case bubbletea.KeyDown:
		m.slash.cursor = min(len(list)-1, cur+1)
	case bubbletea.KeyTab:
		m.setCommandInput("/" + list[cur].name + " ")
		m.slash = slashState{}
	case bubbletea.KeyEsc:
		m.slash.hidden = m.messageLines[0]
	default:
		return false
	}
	return true
}

// slashEnter runs the highlighted suggestion when Enter is pressed on a
// partly typed command. ok is false when no suggestion list is showing.
func (m *Model) slashEnter() (bubbletea.Cmd, bool) {
	list := m.slashCandidates()
	if len(list) == 0 {
		return nil, false
	}
	d := list[max(0, min(m.slash.cursor, len(list)-1))]
	m.slash = slashState{}
	m.messageLines = []string{""}
	m.currentLine, m.cursorPos = 0, 0
	return m.useCommand(d), true
}

// renderSlashOverlay draws the suggestions over the last rows of the body.
func (m Model) renderSlashOverlay(body string, budget int) string {
	list := m.slashCandidates()
	if len(list) == 0 {
		return body
	}
	rows := min(len(list), 7, max(1, budget-1))
	cursor := max(0, min(m.slash.cursor, len(list)-1))
	start := max(0, min(cursor-rows+1, len(list)-rows))
	width := min(90, max(24, m.terminalWidth-4))
	usageWidth := 0
	for _, d := range list {
		usageWidth = max(usageWidth, lipgloss.Width(d.usage()))
	}
	usageWidth = min(usageWidth, width/2)
	box := []string{" " + mutedStyle.Render(truncate("Commands  ·  ↑↓ choose  ·  Enter run  ·  Tab complete  ·  Esc hide", width-2))}
	for i := start; i < start+rows; i++ {
		line := m.helpRow(list[i], i == cursor, usageWidth, width)
		line = padRight(ansi.Truncate(line, width, "…"), width)
		if i == cursor {
			line = withBackground(line, colorSelected, width)
		}
		box = append(box, line)
	}
	lines := strings.Split(body, "\n")
	for len(lines) < budget {
		lines = append(lines, "")
	}
	first := len(lines) - len(box)
	for i, row := range box {
		if first+i >= 0 {
			lines[first+i] = " " + ansi.Truncate(row, m.terminalWidth-1, "")
		}
	}
	return strings.Join(lines, "\n")
}
