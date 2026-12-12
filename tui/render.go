package tui

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"
	"unicode"

	"whatsapp-tui/history"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// stripSkinTones removes emoji skin tone modifiers (U+1F3FB–U+1F3FF).
// Width libraries count "👉🏻" as 2 columns, but tmux and many terminals draw
// the modifier as a separate wide glyph (4 columns), which overflows rows and
// breaks the layout. The plain emoji keeps the meaning with a stable width.
func stripSkinTones(s string) string {
	if !strings.ContainsAny(s, "\U0001F3FB\U0001F3FC\U0001F3FD\U0001F3FE\U0001F3FF") {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r >= 0x1F3FB && r <= 0x1F3FF {
			return -1
		}
		return r
	}, s)
}

// truncate shortens plain text to at most max display columns.
func truncate(s string, max int) string {
	s = stripSkinTones(s)
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}

	var b strings.Builder
	width := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if width+rw > max-1 {
			break
		}
		b.WriteRune(r)
		width += rw
	}
	return b.String() + "…"
}

// styledMatch renders text with case-insensitive query hits in the accent
// color. It truncates the plain text first, so escape sequences can never be
// cut in half by the width budget.
func styledMatch(text, query string, base lipgloss.Style, max int) string {
	text = truncate(stripSkinTones(text), max)
	runes := []rune(text)
	needle := []rune(query)
	if len(needle) == 0 || len(needle) > len(runes) {
		return base.Render(text)
	}

	matchesAt := func(i int) bool {
		if i+len(needle) > len(runes) {
			return false
		}
		for j, r := range needle {
			if unicode.ToLower(runes[i+j]) != unicode.ToLower(r) {
				return false
			}
		}
		return true
	}

	var b strings.Builder
	for i := 0; i < len(runes); {
		if matchesAt(i) {
			start := i
			i += len(needle)
			for i < len(runes) && matchesAt(i) {
				i += len(needle)
			}
			b.WriteString(matchStyle.Render(string(runes[start:i])))
			continue
		}
		start := i
		i++
		for i < len(runes) && !matchesAt(i) {
			i++
		}
		b.WriteString(base.Render(string(runes[start:i])))
	}
	return b.String()
}

// renderEmptyState centers a short title and its next action in the pane.
func (m Model) renderEmptyState(title, hint string) string {
	width := m.paneWidth()
	if width < 1 {
		width = 1
	}
	lines := []string{
		lipgloss.PlaceHorizontal(width, lipgloss.Center, titleStyle.Render(title)),
		lipgloss.PlaceHorizontal(width, lipgloss.Center, mutedStyle.Render(hint)),
	}
	return strings.Join(lines, "\n")
}

// renderEmptyStateIn centers an empty state in a body of the given height.
func (m Model) renderEmptyStateIn(height int, title, hint string) string {
	if height < 2 {
		height = 2
	}
	return lipgloss.Place(m.paneWidth(), height, lipgloss.Center, lipgloss.Center, m.renderEmptyState(title, hint))
}

// padBetween places right at the end of a line of the given width.
func padBetween(left, right string, width int) string {
	leftWidth := lipgloss.Width(left)
	rightWidth := lipgloss.Width(right)
	if leftWidth+rightWidth >= width {
		return left
	}
	return left + strings.Repeat(" ", width-leftWidth-rightWidth) + right
}

// padRight pads a styled cell to a fixed column width.
func padRight(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

// padLeft pads a styled cell on the left to a fixed column width.
func padLeft(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return strings.Repeat(" ", width-w) + s
	}
	return s
}

// initials returns up to two uppercase initials for a name.
func initials(name string) string {
	fields := strings.Fields(strings.TrimPrefix(name, "~ ")) // profile names are shown as "~ Name"
	if len(fields) == 0 {
		return "?"
	}
	if len(fields) == 1 {
		runes := []rune(fields[0])
		if len(runes) == 0 {
			return "?"
		}
		return strings.ToUpper(string(runes[0]))
	}
	first := []rune(fields[0])[0]
	second := []rune(fields[1])[0]
	return strings.ToUpper(string(first) + string(second))
}

func avatarColor(name string) lipgloss.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return avatarColors[int(h.Sum32())%len(avatarColors)]
}

// avatar renders a small colored avatar with the name's initials.
func avatar(name string) string {
	return lipgloss.NewStyle().
		Background(avatarColor(name)).
		Foreground(colorOnAccent).
		Bold(true).
		Width(4).
		Align(lipgloss.Center).
		Render(initials(name))
}

func unreadBadge(count int) string {
	label := fmt.Sprintf("%d", count)
	if count > 99 {
		label = "99+"
	}
	return unreadStyle.Render(label)
}

// listTime formats a timestamp the way chat lists do: time for today,
// "Yesterday", weekday within the last week, otherwise a short date.
func listTime(t time.Time) string {
	now := time.Now()
	day := func(t time.Time) time.Time {
		y, mo, d := t.Date()
		return time.Date(y, mo, d, 0, 0, 0, 0, t.Location())
	}
	days := int(day(now).Sub(day(t)).Hours() / 24)
	switch {
	case days <= 0:
		return t.Format("15:04")
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Format("Monday")
	default:
		return t.Format("02/01/06")
	}
}

// dayLabel formats the date separator shown between messages.
func dayLabel(t time.Time) string {
	switch l := listTime(t); {
	case strings.Contains(l, ":"):
		return "Today"
	case l == "Yesterday" || !strings.Contains(l, "/"):
		return l
	}
	if t.Year() == time.Now().Year() {
		return t.Format("Mon 2 Jan")
	}
	return t.Format("Mon 2 Jan 2006")
}

// lastConversation returns the most recent stored message for a chat.
func (m Model) lastConversation(chatJID string) (history.Conversation, bool) {
	for _, c := range m.conversations {
		if c.ChatJID == chatJID {
			return c, true
		}
	}
	return history.Conversation{}, false
}

// conversationLabel builds the one-line preview shown in chat lists.
func conversationLabel(c history.Conversation) string {
	label := messageMediaLabel(history.Message{
		Text:      c.Text,
		MediaType: c.MediaType,
		MediaName: c.MediaName,
	})
	return strings.ReplaceAll(label, "\n", " ")
}

// subtitle describes a chat under its name in the chat header.
func (m Model) subtitle(chatJID string) string {
	switch {
	case strings.HasSuffix(chatJID, "@g.us"):
		return "Group chat"
	case strings.HasSuffix(chatJID, "@newsletter"):
		return "Channel"
	case chatJID == "status@broadcast":
		return "Status updates"
	case strings.Contains(chatJID, "@"):
		return chatJID
	}
	if _, saved := m.savedContact(chatJID); !saved {
		return "+" + chatJID + "  ·  /name to save contact"
	}
	return "+" + chatJID
}

// connectionPill is a compact, one-line connection state for the header. It
// reads from the live client on every render, so no extra message is needed
// when the socket state changes.
func (m Model) connectionPill() string {
	switch {
	case m.client == nil:
		return warningTextStyle.Render("○ offline")
	case !m.client.IsLoggedIn():
		return warningTextStyle.Render("○ linking")
	case !m.client.IsConnected():
		return warningTextStyle.Render("○ reconnecting")
	default:
		return successTextStyle.Render("● online")
	}
}

// renderBar draws a full-width filled bar with left and right content.
func (m Model) renderBar(left, right string) string {
	width := m.terminalWidth
	inner := width - barStyle.GetHorizontalPadding()
	if inner < 1 {
		inner = 1
	}
	content := ansi.Truncate(padBetween(left, right, inner), inner, "…")
	line := barStyle.Width(width).Render(content)
	return withBackground(line, colorBar, width)
}

// renderHeader is the shared header used by contacts, chats and scheduled.
func (m Model) renderHeader(left, right string) string {
	return m.renderBar(left, right)
}

// renderNote draws a one-line muted note without letting it exceed the pane.
func (m Model) renderNote(text string) string {
	return mutedStyle.Render(truncate(text, max(1, m.paneWidth())))
}

func (m Model) renderSectionLabel(label, right string) string {
	width := m.terminalWidth - 2
	if width < 1 {
		width = 1
	}
	return " " + padBetween(sectionStyle.Render(label), mutedStyle.Render(right), width)
}

func (m Model) renderSearch() string {
	return m.renderSearchBox(m.searchQuery, mutedStyle.Render("Search contacts"), m.searchQuery != "", true)
}

// renderChatSearch draws the recent chats search box, which is opened with /.
func (m Model) renderChatSearch() string {
	placeholder := mutedStyle.Render("Search chats  ") + keyStyle.Render("/")
	if m.chatSearching {
		placeholder = mutedStyle.Render("Search chats by name or number")
	}
	return m.renderSearchBox(m.chatSearch, placeholder, m.chatSearching || m.chatSearch != "", m.chatSearching)
}

func (m Model) renderSearchBox(query, placeholder string, active, cursor bool) string {
	innerWidth := m.terminalWidth - 4
	if innerWidth < 10 {
		innerWidth = 10
	}

	style := searchBarStyle
	if active {
		style = searchBarActiveStyle
	}
	text := placeholder
	if query != "" {
		text = normalStyle.Render(truncate(query, innerWidth-6))
	}

	content := accentStyle.Render("⌕ ") + text
	if cursor {
		content += accentStyle.Render(" ▏")
	}
	return style.Width(innerWidth).Render(content)
}

// listRange returns the visible slice bounds for a scrolled list.
func (m Model) listRange(scroll, total int) (int, int) {
	start := scroll
	if start > total {
		start = total
	}
	end := start + m.listRows()
	if end > total {
		end = total
	}
	return start, end
}

// renderAddContactRow is the selectable "New contact" row above the contacts.
func (m Model) renderAddContactRow() string {
	hint := "Add someone by phone number"
	if query := strings.TrimSpace(m.searchQuery); query != "" {
		hint = "Add \"" + query + "\" as a new contact"
	}
	plus := lipgloss.NewStyle().Background(colorAccent).Foreground(colorOnAccent).Bold(true).Width(4).Align(lipgloss.Center).Render("+")
	return m.renderListRowWithAvatar(plus, "New contact", "/new", hint, 0, m.addContactSelected())
}

func (m Model) renderContactList() string {
	start, end := m.listRange(m.scrollOffset, len(m.filteredContacts))

	lines := []string{m.renderAddContactRow()}
	for i := start; i < end; i++ {
		c := m.filteredContacts[i]
		conv, hasConv := m.lastConversation(c.Number)
		preview, when := c.Number, ""
		if hasConv {
			preview = conversationLabel(conv)
			if conv.FromMe {
				preview = "You: " + preview
			}
			when = listTime(conv.Timestamp)
		}
		lines = append(lines, m.renderListRowQuery(avatar(c.Name), c.Name, when, preview, m.searchQuery, m.unread[c.Number], i == m.selected && !m.addRowSelected))
	}
	if len(m.filteredContacts) == 0 {
		title, hint := "No matching contacts", "Try another name or number"
		if len(m.contacts) == 0 {
			title, hint = "No contacts yet", "Enter adds one · Tab opens recent chats"
		}
		return strings.Join([]string{
			m.renderAddContactRow(),
			m.renderEmptyStateIn(2*m.listRows(), title, hint),
		}, "\n")
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderChatsList() string {
	start, end := m.listRange(m.convScroll, len(m.chatList))

	var lines []string
	for i := start; i < end; i++ {
		c := m.chatList[i]
		preview := conversationLabel(c)
		if c.FromMe {
			preview = "You: " + preview
		}
		when := listTime(c.Timestamp)
		if status := m.listStatus(c.ChatJID); status != "" {
			when = status + "  ·  " + when
		}
		if m.chatSearch != "" && m.isArchived(c.ChatJID) {
			when = "Archived  ·  " + when
		}
		name := m.chatName(c.ChatJID)
		lines = append(lines, m.renderListRowQuery(avatar(name), name, when, preview, m.chatSearch, m.unread[c.ChatJID], i == m.convSelected))
	}
	if len(lines) == 0 {
		title, hint := "No conversations yet", "Tab opens contacts · / searches"
		if m.showArchived {
			title, hint = "No archived chats", "V returns to recent chats"
		}
		if m.chatSearch != "" {
			title, hint = "No chats match your search", "Try another name or number · Esc clears search"
		}
		return m.renderEmptyStateIn(2*m.listRows(), title, hint)
	}
	return strings.Join(lines, "\n")
}

// renderListRow draws a two-line chat/contact row: avatar, name and time on
// top, message preview and unread badge below.
func (m Model) renderListRow(name, when, preview string, unread int, selected bool) string {
	return m.renderListRowWithAvatar(avatar(name), name, when, preview, unread, selected)
}

// renderListRowTag is renderListRow with a short leading tag, used for the
// scheduled screen and the new-contact record.
func listTagAvatar(tag, name string) string {
	if tag == "" {
		return avatar(name)
	}
	return lipgloss.NewStyle().
		Background(colorAccent).
		Foreground(colorOnAccent).
		Bold(true).
		Width(4).
		Align(lipgloss.Center).
		Render(truncate(tag, 4))
}

func (m Model) renderListRowTag(tag, name, when, preview string, unread int, selected bool) string {
	return m.renderListRowWithAvatar(listTagAvatar(tag, name), name, when, preview, unread, selected)
}

func (m Model) listRowMetrics(unread int) (int, string) {
	const indent = 7 // bar + space + avatar + space
	textWidth := m.terminalWidth - indent - 1
	if textWidth < 10 {
		textWidth = 10
	}
	badge := ""
	if unread > 0 {
		badge = unreadBadge(unread)
	}
	return textWidth, badge
}

func listRowStyles(selected bool, unread int) (lipgloss.Style, lipgloss.Style, lipgloss.Style) {
	nameStyle := normalStyle
	timeStyle := mutedStyle
	previewStyle := mutedStyle
	if selected || unread > 0 {
		nameStyle = titleStyle
	}
	if selected {
		timeStyle, previewStyle = secondaryStyle, secondaryStyle
	}
	if unread > 0 {
		timeStyle = successTextStyle
		previewStyle = secondaryStyle
	}
	return nameStyle, timeStyle, previewStyle
}

func (m Model) assembleListRow(av, nameCell, whenCell, previewCell, badge string, selected bool) string {
	const indent = 7
	textWidth, _ := m.listRowMetrics(0)
	bar := " "
	if selected {
		bar = selectionMarkerStyle.Render("▌")
	}
	line1 := padBetween(nameCell, whenCell, textWidth)
	line2 := padBetween(previewCell, badge, textWidth)

	top := bar + " " + av + " " + line1
	bottom := bar + strings.Repeat(" ", indent-1) + line2
	if selected {
		top = withBackground(top, colorSelected, m.terminalWidth)
		bottom = withBackground(bottom, colorSelected, m.terminalWidth)
	}
	return top + "\n" + bottom
}

func (m Model) renderListRowWithAvatar(av, name, when, preview string, unread int, selected bool) string {
	textWidth, badge := m.listRowMetrics(unread)
	nameStyle, timeStyle, previewStyle := listRowStyles(selected, unread)
	nameCell := nameStyle.Render(truncate(name, max(1, textWidth-lipgloss.Width(when)-1)))
	whenCell := timeStyle.Render(when)
	previewCell := previewStyle.Render(truncate(preview, max(1, textWidth-lipgloss.Width(badge)-1)))
	return m.assembleListRow(av, nameCell, whenCell, previewCell, badge, selected)
}

// renderListRowQuery is the list row used by searchable screens. Query hits
// stay in the same cell while taking the teal emphasis color.
func (m Model) renderListRowQuery(av, name, when, preview, query string, unread int, selected bool) string {
	textWidth, badge := m.listRowMetrics(unread)
	nameStyle, timeStyle, previewStyle := listRowStyles(selected, unread)
	nameCell := styledMatch(name, query, nameStyle, max(1, textWidth-lipgloss.Width(when)-1))
	whenCell := timeStyle.Render(when)
	previewCell := styledMatch(preview, query, previewStyle, max(1, textWidth-lipgloss.Width(badge)-1))
	return m.assembleListRow(av, nameCell, whenCell, previewCell, badge, selected)
}

// renderListRowStyledTime lets the scheduled screen put a state chip in the
// time column without an outer style overriding the chip's own colors.
func (m Model) renderListRowStyledTime(av, name, whenCell, preview string, unread int, selected bool) string {
	textWidth, badge := m.listRowMetrics(unread)
	nameStyle, _, previewStyle := listRowStyles(selected, unread)
	nameCell := nameStyle.Render(truncate(name, max(1, textWidth-lipgloss.Width(whenCell)-1)))
	previewCell := previewStyle.Render(truncate(preview, max(1, textWidth-lipgloss.Width(badge)-1)))
	return m.assembleListRow(av, nameCell, whenCell, previewCell, badge, selected)
}

func (m Model) renderChatHeader() string {
	const indent = 6 // avatar + space, inside the bar padding
	textWidth := m.terminalWidth - barStyle.GetHorizontalPadding() - indent
	if textWidth < 10 {
		textWidth = 10
	}

	name := m.chatName(m.activeChat)
	hint := m.connectionPill() + "  " + keyStyle.Render("Esc") + mutedStyle.Render(" back")
	line1 := avatar(name) + "  " + padBetween(
		titleStyle.Render(truncate(name, textWidth-lipgloss.Width(hint)-2)),
		hint,
		textWidth,
	)
	subtitle := m.subtitle(m.activeChat)
	if unread := m.unread[m.activeChat]; unread > 0 {
		subtitle += "  " + unreadBadge(unread)
	}
	line2 := strings.Repeat(" ", indent) + mutedStyle.Render(truncate(subtitle, textWidth))

	width := m.terminalWidth
	return withBackground(barStyle.Width(width).Render(line1+"\n"+line2), colorBar, width)
}

func (m Model) renderChatMessages() string {
	budget := m.chatLineBudget()
	if m.emojiPick != nil {
		return m.renderEmojiPicker(budget)
	}
	if m.filePick != nil {
		return m.renderFilePicker(budget)
	}
	if len(m.chatMessages) == 0 {
		empty := m.renderEmptyState("No messages yet", "Say hi, or press / for commands")
		return lipgloss.Place(m.terminalWidth, budget, lipgloss.Center, lipgloss.Center, empty)
	}

	if m.gallery != nil {
		return m.renderGallery(budget)
	}
	if m.info != nil {
		return m.renderInfoCard(budget)
	}
	if m.forward != nil {
		return m.renderForwardChooser(budget)
	}
	if m.selectionActive() {
		return m.paintWallpaper(padTop(m.renderSelectionView(budget), budget))
	}
	if m.docChoice != nil {
		return m.renderDocumentChooser(budget)
	}

	lines, _ := m.visibleChatLines()
	return m.renderSlashOverlay(m.renderMentionOverlay(m.paintWallpaper(strings.Join(lines, "\n")), budget), budget)
}

// chatLineOwner records which message rendered a body row. Separator rows
// (date chips and the unread divider) carry the message index but are not
// bubble rows, so mouse clicks there never open a document.
type chatLineOwner struct {
	message int
	bubble  bool
}

// visibleChatLines replays the exact block selection, clipping and top padding
// used by renderChatMessages, and returns an owner for every body row. Both
// rendering and mouse hit testing use it so click targets cannot drift.
func (m Model) visibleChatLines() ([]string, []chatLineOwner) {
	budget := m.chatLineBudget()
	start := m.chatScroll
	if start < 0 {
		start = 0
	}
	if start >= len(m.chatMessages) {
		start = len(m.chatMessages) - 1
	}

	atBottom := start >= m.maxChatScroll()
	type block struct {
		lines  []string
		owners []chatLineOwner
	}
	var blocks []block
	used := 0
	add := func(i int) {
		blockLines := strings.Split(m.messageBlock(i, m.isSelectedMessage(i)), "\n")
		prefix := m.messagePrefixLines(i)
		owners := make([]chatLineOwner, len(blockLines))
		for row := range blockLines {
			owners[row] = chatLineOwner{message: i, bubble: row >= prefix}
		}
		blocks = append(blocks, block{lines: blockLines, owners: owners})
		used += len(blockLines)
	}

	if atBottom {
		// Fill from the newest message upwards; the oldest block may be
		// taller than the space left and is clipped at the top below.
		for i := len(m.chatMessages) - 1; i >= start && used < budget; i-- {
			add(i)
		}
		for i, j := 0, len(blocks)-1; i < j; i, j = i+1, j-1 {
			blocks[i], blocks[j] = blocks[j], blocks[i]
		}
	} else {
		// Fill downwards; the last block may be clipped at the bottom below.
		for i := start; i < len(m.chatMessages) && used < budget; i++ {
			add(i)
		}
	}

	var lines []string
	var owners []chatLineOwner
	for _, b := range blocks {
		lines = append(lines, b.lines...)
		owners = append(owners, b.owners...)
	}
	if len(lines) > budget {
		if atBottom {
			lines, owners = lines[len(lines)-budget:], owners[len(owners)-budget:]
		} else {
			lines, owners = lines[:budget], owners[:budget]
		}
	}
	if missing := budget - len(lines); missing > 0 {
		paddedLines := make([]string, 0, budget)
		paddedOwners := make([]chatLineOwner, 0, budget)
		for i := 0; i < missing; i++ {
			paddedLines = append(paddedLines, "")
			paddedOwners = append(paddedOwners, chatLineOwner{message: -1})
		}
		lines = append(paddedLines, lines...)
		owners = append(paddedOwners, owners...)
	}
	return lines, owners
}

// messagePrefixLines counts the separator rows messageBlock puts above the
// bubble for message i.
func (m Model) messagePrefixLines(i int) int {
	if i < 0 || i >= len(m.chatMessages) {
		return 0
	}
	prefix := 0
	if i == 0 || !sameMessageDay(m.chatMessages[i-1].Timestamp, m.chatMessages[i].Timestamp) {
		prefix++
	}
	if i == m.unreadDividerIndex() {
		prefix++
	}
	return prefix
}

// paintWallpaper fills only the blank rows above a short conversation with a
// faint dot grid. It adds no lines and never paints over message text.
func (m Model) paintWallpaper(content string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		// A Sixel placeholder row is blank text plus an invisible marker:
		// painting over it would remove the image.
		if strings.TrimSpace(ansi.Strip(line)) != "" || sixelMarkerRe.MatchString(line) {
			break
		}
		lines[i] = m.wallpaperLine(i)
	}
	return strings.Join(lines, "\n")
}

func (m Model) wallpaperLine(row int) string {
	width := max(1, m.terminalWidth)
	var line strings.Builder
	for col := 0; col < width; col++ {
		dot := (col+row*4)%9 == 0
		if dot {
			line.WriteString("·")
		} else {
			line.WriteByte(' ')
		}
	}
	return wallpaperStyle.Render(line.String())
}

// padTop pushes content to the bottom of an area of the given height, so a
// short conversation sits just above the input like in mobile chat apps.
func padTop(content string, height int) string {
	if missing := height - (strings.Count(content, "\n") + 1); missing > 0 {
		return strings.Repeat("\n", missing) + content
	}
	return content
}

// selectionActive reports whether a message picker (react, action, save or
// play) is open.
func (m Model) selectionActive() bool {
	return m.selecting() || m.savingMedia || m.choosingAudio
}

// selectionTarget is the message highlighted by the open picker.
func (m Model) selectionTarget() int {
	switch {
	case m.finding && m.findPos >= 0 && m.findPos < len(m.findMatches):
		return m.findMatches[m.findPos]
	case m.choosingAudio:
		return m.audioTarget
	case m.savingMedia:
		return m.saveTarget
	default:
		return m.reactionTarget
	}
}

func (m Model) isSelectedMessage(i int) bool {
	return m.selectionActive() && i == m.selectionTarget()
}

// renderSelectionView shows the selected message with surrounding context.
func (m Model) renderSelectionView(budget int) string {
	target := m.selectionTarget()
	if target < 0 {
		target = 0
	}
	if target >= len(m.chatMessages) {
		target = len(m.chatMessages) - 1
	}

	targetBlock := m.messageBlock(target, true)
	targetLines := strings.Split(targetBlock, "\n")
	if len(targetLines) > budget {
		return strings.Join(targetLines[:budget], "\n")
	}

	used := len(targetLines)
	blocks := []string{targetBlock}

	aboveLimit := budget / 2
	aboveUsed := 0
	var above []string
	for i := target - 1; i >= 0; i-- {
		b := m.messageBlock(i, false)
		h := strings.Count(b, "\n") + 1
		if aboveUsed+h > aboveLimit {
			break
		}
		above = append(above, b)
		aboveUsed += h
	}
	for i, j := 0, len(above)-1; i < j; i, j = i+1, j-1 {
		above[i], above[j] = above[j], above[i]
	}
	blocks = append(above, blocks...)
	used += aboveUsed

	for i := target + 1; i < len(m.chatMessages); i++ {
		b := m.messageBlock(i, false)
		h := strings.Count(b, "\n") + 1
		if used+h > budget {
			break
		}
		blocks = append(blocks, b)
		used += h
	}

	return strings.Join(blocks, "\n")
}

func sameMessageDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// messageSender identifies the author of a message for visual grouping.
func messageSender(msg history.Message) string {
	if msg.FromMe {
		return "me"
	}
	if msg.SenderJID != "" {
		return msg.SenderJID
	}
	return msg.ChatJID
}

func (m Model) groupedWithPrevious(i int) bool {
	if i <= 0 {
		return false
	}
	prev, msg := m.chatMessages[i-1], m.chatMessages[i]
	return sameMessageDay(prev.Timestamp, msg.Timestamp) && messageSender(prev) == messageSender(msg)
}

func (m Model) groupedWithNext(i int) bool {
	if i < 0 || i+1 >= len(m.chatMessages) {
		return false
	}
	msg, next := m.chatMessages[i], m.chatMessages[i+1]
	return sameMessageDay(msg.Timestamp, next.Timestamp) && messageSender(msg) == messageSender(next)
}

// unreadDividerIndex finds the first unread incoming message. The badge is a
// count, not a stored cursor, so count backwards through incoming messages and
// treat the last N as unread. Outgoing messages and protocol entries don't
// raise a badge and are skipped.
func (m Model) unreadDividerIndex() int {
	if m.step != 1 || m.activeChat == "" {
		return -1
	}
	count := m.unread[m.activeChat]
	if count <= 0 {
		return -1
	}
	seen, first := 0, -1
	for i := len(m.chatMessages) - 1; i >= 0; i-- {
		msg := m.chatMessages[i]
		if msg.FromMe || (msg.Text == "" && msg.MediaType == "") {
			continue
		}
		first = i
		seen++
		if seen >= count {
			return i
		}
	}
	// The badge can count messages older than the loaded history; if so, the
	// oldest loaded incoming message is still the start of the unread run.
	return first
}

// renderUnreadDivider is a one-line teal rule above the first unread message.
func (m Model) renderUnreadDivider() string {
	const label = " new messages "
	rule := max(0, m.terminalWidth-lipgloss.Width(label))
	left := rule / 2
	return unreadDividerStyle.Render(
		strings.Repeat("─", left) + label + strings.Repeat("─", rule-left),
	)
}

// messageBlock renders message i, preceded by a date separator when it is
// the first message of a new day. Consecutive messages from one sender share
// their sender label and show the time on the last bubble only.
func (m Model) messageBlock(i int, selected bool) string {
	msg := m.chatMessages[i]
	showSender := !m.groupedWithPrevious(i)
	showTime := !m.groupedWithNext(i)
	bubble := m.renderMessageBubble(msg, selected, showSender, showTime)

	var parts []string
	if i == 0 || !sameMessageDay(m.chatMessages[i-1].Timestamp, msg.Timestamp) {
		chip := dateChipStyle.Render(dayLabel(msg.Timestamp))
		parts = append(parts, lipgloss.PlaceHorizontal(m.terminalWidth, lipgloss.Center, chip))
	}
	if i == m.unreadDividerIndex() {
		parts = append(parts, m.renderUnreadDivider())
	}
	parts = append(parts, bubble)
	return strings.Join(parts, "\n")
}

func (m Model) bubbleWidths() (int, int) {
	maxTotal := m.terminalWidth * 2 / 3
	if maxTotal > m.terminalWidth-6 {
		maxTotal = m.terminalWidth - 6
	}
	if maxTotal < 18 {
		maxTotal = m.terminalWidth - 4
	}
	if maxTotal < 12 {
		maxTotal = 12
	}

	maxStyleWidth := maxTotal - 2 // account for the rounded border
	if maxStyleWidth < 8 {
		maxStyleWidth = 8
	}
	return maxTotal, maxStyleWidth
}

func (m Model) renderMessageBubble(msg history.Message, selected, showSender, showTime bool) string {
	if msg.MediaType != "" {
		return m.renderMediaBubble(msg, selected, showSender, showTime)
	}
	text := m.showMentions(msg.Text)
	if m.finding && m.findQuery != "" {
		text = highlightWords(stripSkinTones(text), findWords(m.findQuery))
	}
	return m.renderBubble(msg, m.withSender(msg, withForwarded(msg, m.withPreview(msg, m.withQuote(msg, text))), showSender), 0, selected, showTime)
}

// withQuote puts the quoted message of a reply above its text on one quiet
// line: a muted divider, the author, then the original message.
func (m Model) withQuote(msg history.Message, content string) string {
	if msg.ReplyID == "" {
		return content
	}
	_, maxStyleWidth := m.bubbleWidths()
	width := maxStyleWidth - 6
	if width < 4 {
		width = 4
	}
	quoted := singleLine(msg.ReplyText)
	if quoted == "" {
		quoted = "Original message"
	}
	name := truncate(singleLine(m.quoteLabel(msg)), max(1, width/3))
	room := max(1, width-lipgloss.Width(name)-3)
	dividerStyle, authorStyle, quoteStyle := mutedStyle, accentBoldStyle, secondaryStyle
	if msg.FromMe {
		dividerStyle, authorStyle, quoteStyle = bubbleTimeSentStyle, quoteAuthorSentStyle, bubbleTimeSentStyle
	}
	line := dividerStyle.Render("│ ") + authorStyle.Render(name+":") + " " +
		quoteStyle.Render(truncate(quoted, room))
	return line + "\n" + content
}

// withForwarded adds WhatsApp's "Forwarded" label above forwarded messages.
func withForwarded(msg history.Message, content string) string {
	if !msg.Forwarded {
		return content
	}
	style := mutedStyle
	if msg.FromMe {
		style = bubbleTimeSentStyle
	}
	return style.Italic(true).Render("↪ Forwarded") + "\n" + content
}

// withSender prefixes group messages from others with the sender's name,
// colored to match their avatar, unless the previous bubble already named
// the same sender.
func (m Model) withSender(msg history.Message, content string, show bool) string {
	if !show || !strings.Contains(msg.ChatJID, "@g.us") || msg.FromMe {
		return content
	}
	sender := singleLine(m.senderName(msg))
	if sender == "" {
		return content
	}
	label := lipgloss.NewStyle().Foreground(avatarColor(sender)).Bold(true).Render(sender)
	return label + "\n" + content
}

func (m Model) renderMediaBubble(msg history.Message, selected, showSender, showTime bool) string {
	_, maxStyleWidth := m.bubbleWidths()
	content := messageMediaLabel(msg)
	if msg.MediaType == "document" {
		// A quiet underlined label is the click affordance; it adds no row.
		lines := strings.Split(content, "\n")
		lines[0] = documentLinkStyle.Render(lines[0])
		content = strings.Join(lines, "\n")
	}

	if playKind(msg) != "" {
		switch {
		case msg.WaID != "" && msg.WaID == m.playingID && m.player != nil:
			content += "\n" + accentStyle.Render("▶ playing")
		case msg.WaID != "" && msg.WaID == m.playingID:
			content += "\n" + mutedStyle.Render("… loading")
		case isPlayable(msg):
			content += "\n" + mutedStyle.Render("/play")
		}
	}
	if msg.MediaType == "image" {
		if m.mediaPending[msg.WaID] {
			content += "\n" + mutedStyle.Render("… downloading image")
		} else if errText := m.mediaErrors[msg.WaID]; errText != "" {
			content += "\n" + errorTextStyle.Render("! "+errText)
		}
	}
	content = m.withSender(msg, withForwarded(msg, m.withQuote(msg, content)), showSender)

	var imageBlock string
	imageWidth := 0
	if msg.MediaType == "image" && msg.MediaPath != "" && !m.mediaPending[msg.WaID] {
		maxRows := maxImageRows
		if budget := m.chatLineBudget(); budget > 0 {
			// Half the chat height at most, like WhatsApp: a full-height
			// image leaves room for nothing else, one picture per screen.
			maxRows = min(maxRows, max(6, budget/2))
			reserve := mediaBubbleReserve(content, maxStyleWidth-2, showTime)
			if maxRows > budget-reserve {
				maxRows = budget - reserve
			}
		}
		if maxRows < 3 {
			maxRows = 3
		}
		maxCols := m.terminalWidth - 4
		if maxTotal, _ := m.bubbleWidths(); maxCols > maxTotal {
			maxCols = maxTotal // keep the image as wide as its caption bubble at most
		}
		if maxCols > maxImageCols {
			maxCols = maxImageCols
		}
		if maxCols < 8 {
			maxCols = 8
		}
		if preview, err := m.imagePreview(msg.MediaPath, maxCols, maxRows); err == nil {
			imageBlock = preview
			if first, _, _ := strings.Cut(preview, "\n"); first != "" {
				imageWidth = lipgloss.Width(first)
			}
		} else {
			content += "\n" + mutedStyle.Render("Preview unavailable")
		}
	}

	bubble := m.renderBubble(msg, content, imageWidth, selected, showTime)
	if imageBlock == "" {
		return bubble
	}

	align := lipgloss.Left
	if msg.FromMe {
		align = lipgloss.Right
	}
	lines := strings.Split(imageBlock, "\n")
	for i := range lines {
		lines[i] = lipgloss.PlaceHorizontal(m.terminalWidth, align, lines[i])
	}
	return strings.Join(lines, "\n") + "\n" + bubble
}

func mediaBubbleReserve(content string, width int, showTime bool) int {
	if width < 1 {
		width = 1
	}
	lines := 0
	for _, line := range strings.Split(content, "\n") {
		w := lipgloss.Width(line)
		if w <= 0 {
			lines++
			continue
		}
		lines += (w + width - 1) / width
	}
	reserve := lines + 2
	if showTime {
		reserve++
	}
	return reserve
}

func (m Model) renderBubble(msg history.Message, content string, forcedWidth int, selected, showTime bool) string {
	_, maxStyleWidth := m.bubbleWidths()

	content = stripSkinTones(content)
	reactionPills := renderReactionPills(msg.Reactions, msg.FromMe)
	contentWidth := lipgloss.Width(content)
	if w := lipgloss.Width(reactionPills); w > contentWidth {
		contentWidth = w
	}

	styleWidth := contentWidth + 2 // + horizontal padding
	if forcedWidth > styleWidth {
		styleWidth = forcedWidth
	}
	if styleWidth > maxStyleWidth {
		styleWidth = maxStyleWidth
	}
	if styleWidth < 10 {
		styleWidth = 10
	}
	innerWidth := styleWidth - 2
	if innerWidth < 6 {
		innerWidth = 6
	}

	bubbleStyle := receivedBubbleStyle
	fill := colorSurface
	timeStyle := bubbleTimeRecvStyle
	align := lipgloss.Left
	if msg.FromMe {
		bubbleStyle = sentBubbleStyle
		fill = colorSent
		timeStyle = bubbleTimeSentStyle
		align = lipgloss.Right
	}
	if showTime {
		// The tail belongs to the last bubble in a sender's run, which is
		// also the one carrying the timestamp.
		if msg.FromMe {
			bubbleStyle = sentTailBubbleStyle
		} else {
			bubbleStyle = receivedTailBubbleStyle
		}
	}
	if selected {
		bubbleStyle = bubbleStyle.BorderForeground(colorSelectionBar)
	}

	body := content
	if reactionPills != "" {
		body += "\n" + lipgloss.NewStyle().Width(innerWidth).Render(reactionPills)
	}
	if showTime {
		stamp := msg.Timestamp.Format("15:04")
		if msg.Edited {
			stamp = "edited " + stamp
		}
		if msg.Starred {
			stamp = "★ " + stamp
		}
		body += "\n" + timeStyle.Width(innerWidth).Align(lipgloss.Right).Render(stamp)
	}
	bubble := bubbleStyle.Width(styleWidth).Render(withBackground(body, fill, 0))

	// Keep a one-column gutter from the screen edge.
	if align == lipgloss.Right {
		return lipgloss.PlaceHorizontal(m.terminalWidth-1, align, bubble)
	}
	return lipgloss.PlaceHorizontal(m.terminalWidth, align, lipgloss.NewStyle().PaddingLeft(1).Render(bubble))
}

type reactionTotal struct {
	emoji string
	count int
}

// reactionTotals orders reactions by count, then emoji, so the bubble never
// changes when the map iteration order changes.
func reactionTotals(reactions map[string]string) []reactionTotal {
	counts := make(map[string]int)
	for _, emoji := range reactions {
		if emoji != "" {
			counts[emoji]++
		}
	}
	totals := make([]reactionTotal, 0, len(counts))
	for emoji, count := range counts {
		totals = append(totals, reactionTotal{emoji: emoji, count: count})
	}
	sort.Slice(totals, func(i, j int) bool {
		if totals[i].count != totals[j].count {
			return totals[i].count > totals[j].count
		}
		return totals[i].emoji < totals[j].emoji
	})
	return totals
}

// renderReactionPills renders up to three reactions as compact chips inside
// the bubble. Longer sets collapse into one +N chip so the bubble stays short.
func renderReactionPills(reactions map[string]string, sent bool) string {
	totals := reactionTotals(reactions)
	if len(totals) == 0 {
		return ""
	}
	style := reactionRecvPillStyle
	if sent {
		style = reactionSentPillStyle
	}

	parts := make([]string, 0, min(3, len(totals))+1)
	for i, total := range totals {
		if i == 3 {
			parts = append(parts, style.Render(fmt.Sprintf("+%d", len(totals)-3)))
			break
		}
		label := stripSkinTones(total.emoji)
		if total.count > 1 {
			label = fmt.Sprintf("%s %d", label, total.count)
		}
		parts = append(parts, style.Render(label))
	}
	return strings.Join(parts, " ")
}

// reactionSummary keeps a plain-text form for callers that do not want chips.
func reactionSummary(reactions map[string]string) string {
	totals := reactionTotals(reactions)
	parts := make([]string, len(totals))
	for i, total := range totals {
		if total.count > 1 {
			parts[i] = fmt.Sprintf("%s %d", total.emoji, total.count)
		} else {
			parts[i] = total.emoji
		}
	}
	return strings.Join(parts, "  ")
}

// renderInputField draws a bordered composer line, used while recording.
func (m Model) renderInputField(content string) string {
	innerWidth := m.terminalWidth - 4
	if innerWidth < 10 {
		innerWidth = 10
	}
	return inputBarStyle.Width(innerWidth).Render(content)
}

func (m Model) renderInput() string {
	innerWidth := m.terminalWidth - 4
	if innerWidth < 10 {
		innerWidth = 10
	}
	cursor := accentStyle.Render("▏")

	if m.recorder != nil {
		return m.renderRecording()
	}

	if m.attaching {
		text := m.attachInput
		if text == "" {
			text = mutedStyle.Render("Type to filter, or paste a path")
		} else {
			text = normalStyle.Render(truncate(text, max(4, innerWidth-6)))
		}
		return inputBarStyle.Width(innerWidth).Render(accentStyle.Render("📎 ") + text + cursor)
	}

	lines := m.messageLines
	if len(lines) == 0 {
		lines = []string{""}
	}

	rendered := make([]string, 0, len(lines))
	for i, line := range lines {
		if len(lines) == 1 && line == "" {
			hint := "/help"
			if len(m.chatScheduled) > 0 {
				hint = "/later"
			}
			left := cursor + " " + mutedStyle.Render("Type a message")
			hintWidth := max(1, innerWidth-inputBarStyle.GetHorizontalPadding())
			rendered = append(rendered, padBetween(left, mutedStyle.Render(hint), hintWidth))
			continue
		}
		text := normalStyle.Render(line)
		if i == m.currentLine {
			text += cursor
		}
		rendered = append(rendered, text)
	}
	return inputBarStyle.Width(innerWidth).Render(strings.Join(rendered, "\n"))
}

// renderComposerBanner shows the message being replied to or edited, right above the input.
func (m Model) renderComposerBanner() string {
	var label string
	var target *history.Message
	switch {
	case len(m.pendingFiles) > 0:
		return m.renderPendingBanner()
	case m.editing != nil:
		label, target = "✎ Editing message", m.editing
	case m.replyTo != nil:
		who := "You"
		if !m.replyTo.FromMe {
			who = m.senderName(*m.replyTo)
		}
		label, target = "↩ Replying to "+singleLine(who), m.replyTo
	default:
		return ""
	}
	width := m.terminalWidth - 2
	if width < 10 {
		width = 10
	}
	head := accentBoldStyle.Render(label)
	room := width - lipgloss.Width(label) - 5
	line := " " + head + mutedStyle.Render("  "+truncate(singleLine(target.Text), max(room, 1))+"  ·  Esc cancel")
	return truncate(line, width+1)
}

func (m Model) renderCallBanner() string {
	if m.activeCall == nil {
		return ""
	}
	caller := m.chatName(m.activeCall.Caller)
	label := "📞 Incoming call"
	if m.activeCall.IsVideo {
		label = "📹 Incoming video call"
	}
	if m.activeCall.IsGroup {
		label += " (group)"
	}
	text := label + " from " + caller
	hint := "^D reject · Esc hide"

	width := m.terminalWidth - 2
	if width < 10 {
		width = 10
	}
	inner := width - 2
	if inner < 6 {
		inner = 6
	}
	if lipgloss.Width(text)+lipgloss.Width(hint)+2 > inner {
		avail := inner - lipgloss.Width(hint) - 2
		if avail >= 12 {
			text = truncate(text, avail)
		} else {
			hint = ""
		}
	}
	banner := callBannerStyle.Width(width).Render(padBetween(text, hint, inner))
	return withBackground(banner, colorWarning, m.terminalWidth)
}

func (m Model) renderStatus() string {
	if t := m.activeTransfer(); t != nil {
		return m.renderTransfer(t, max(20, m.terminalWidth-2))
	}
	if m.statusMessage == "" {
		return ""
	}
	message := m.statusMessage
	style := secondaryStyle
	switch {
	case m.isSending || m.isUploading || m.isSavingMedia:
		style = accentStyle
	case strings.HasPrefix(message, "❌"):
		style = errorTextStyle
		message = strings.TrimSpace(strings.TrimPrefix(message, "❌"))
	case strings.HasPrefix(message, "✅"):
		style = successTextStyle
		message = strings.TrimSpace(strings.TrimPrefix(message, "✅"))
	case strings.HasPrefix(message, "⚠️"):
		style = warningTextStyle
		message = strings.TrimSpace(strings.TrimPrefix(message, "⚠️"))
	}
	return style.Render("• " + message)
}

var compactHintLabels = map[string]string{
	"Navigate":                      "Move",
	"Open chat":                     "Open",
	"New contact":                   "New",
	"Edit":                          "Edit",
	"Delete":                        "Del",
	"Recent":                        "Recents",
	"Recents":                       "Recents",
	"WhatsApp":                      "WA",
	"Commands":                      "Cmds",
	"New line":                      "NL",
	"Back":                          "Back",
	"Select":                        "Select",
	"Save to downloads/":            "Save",
	"Cancel":                        "Cancel",
	"Select message":                "Select",
	"React":                         "React",
	"Reply":                         "Reply",
	"Delete for everyone":           "Delete all",
	"any other key":                 "Other",
	"Cancel edit":                   "Cancel",
	"Send reply":                    "Send",
	"Message actions":               "Actions",
	"Send file":                     "Send",
	"Clear":                         "Clear",
	"Schedule":                      "Schedule",
	"Send voice message":            "Send voice",
	"Select voice message or video": "Select media",
	"Play":                          "Play",
	"Save edit":                     "Save",
	"Save contact":                  "Save",
	"Archive":                       "Archive",
	"Unarchive":                     "Restore",
	"Send now":                      "Send",
	"Change time":                   "Time",
	"Search or command":             "Search",
	"Type or /command":              "Type /cmd",
	"Close search":                  "Close",
	"Search":                        "Search",
	"Send":                          "Send",
	"Switch field":                  "Field",
	"Next / Save":                   "Next",
	"Discard":                       "Discard",
}

// renderHints turns "Key  Label  •  Key  Label" into styled key hints,
// dropping trailing hints that don't fit in width. Narrow terminals shorten
// labels rather than cutting them mid-word. The older " · " separator is
// accepted too.
func renderHints(hints string, width int) string {
	hints = strings.ReplaceAll(hints, "  •  ", " · ")
	sep := mutedStyle.Render("  ·  ")
	compact := width < 96
	out := ""
	for _, hint := range strings.Split(hints, " · ") {
		key, label, _ := strings.Cut(strings.TrimSpace(hint), " ")
		label = strings.TrimSpace(label)
		if compact {
			if short, ok := compactHintLabels[label]; ok {
				label = short
			}
		}
		part := keyStyle.Render(key)
		if label != "" {
			part += " " + mutedStyle.Render(label)
		}
		next := part
		if out != "" {
			next = out + sep + part
		}
		if lipgloss.Width(next) > width {
			break
		}
		out = next
	}
	return out
}

func (m Model) renderFooter(hints string) string {
	if m.form != nil {
		hints = m.formHints()
	}
	inner := m.terminalWidth - barStyle.GetHorizontalPadding()
	return m.renderBar(renderHints(hints, inner), "")
}

// renderStatusLine is the notification band shown above the footer. A blank
// body-colored line gives it breathing room without pushing the hints aside.
func (m Model) renderStatusLine() string {
	status := m.renderStatus()
	if status == "" {
		return ""
	}
	width := max(1, m.terminalWidth)
	blank := withBackground(strings.Repeat(" ", width), colorBody, width)
	line := withBackground(padRight(" "+truncate(status, max(4, width-1)), width), colorBody, width)
	return blank + "\n" + line
}

// statusLines is the height of the notification band: blank gutter and line.
func (m Model) statusLines() int {
	if m.renderStatus() == "" {
		return 0
	}
	return 2
}
