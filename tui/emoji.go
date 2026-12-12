package tui

import (
	_ "embed"
	"fmt"
	"sort"
	"strings"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The emoji picker works like WhatsApp's: category tabs with a Recent tab
// first, a grid, search by name, and a preview of the highlighted emoji. It
// is drawn in the chat body in place of the messages, like the file picker,
// so it adds no chrome rows. Ctrl+E or /emoji opens it for the composer, and
// "+" in the /react picker opens it to react with any emoji.

//go:embed emoji_data.txt
var emojiData string

type emojiEntry struct {
	char string
	name string
}

type emojiCategory struct {
	icon  string
	title string
	items []emojiEntry
}

// emojiTabs are the picker tabs in WhatsApp's order. Tab 0 is Recent and is
// filled from m.recentEmoji. The icons have no variation selector, so every
// terminal draws them two columns wide.
var emojiTabs = loadEmojiTabs()

// emojiAll is every emoji once, in tab order, for search.
var emojiAll = func() []emojiEntry {
	var all []emojiEntry
	for _, tab := range emojiTabs[1:] {
		all = append(all, tab.items...)
	}
	return all
}()

func loadEmojiTabs() []emojiCategory {
	return parseEmojiTabs(emojiData)
}

// parseEmojiTabs reads the generated table. Trailing carriage returns are
// dropped so a checkout with CRLF line endings (Windows, core.autocrlf) still
// matches group titles and keeps names clean.
func parseEmojiTabs(data string) []emojiCategory {
	tabs := []emojiCategory{
		{icon: "🕘", title: "Recent"},
		{icon: "😀", title: "Smileys & People"},
		{icon: "🐻", title: "Animals & Nature"},
		{icon: "🍔", title: "Food & Drink"},
		{icon: "⚽", title: "Activities"},
		{icon: "🚗", title: "Travel & Places"},
		{icon: "💡", title: "Objects"},
		{icon: "🔣", title: "Symbols"},
		{icon: "🚩", title: "Flags"},
	}
	index := map[string]int{}
	for i, tab := range tabs {
		index[tab.title] = i
	}
	current := -1
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if group, ok := strings.CutPrefix(line, "# group "); ok {
			if i, found := index[group]; found {
				current = i
			} else {
				current = -1
			}
			continue
		}
		char, name, ok := strings.Cut(line, "\t")
		if !ok || current < 1 || strings.HasPrefix(line, "#") {
			continue
		}
		tabs[current].items = append(tabs[current].items, emojiEntry{char: char, name: name})
	}
	return tabs
}

// emojiNames maps an emoji to its name, for recents and the preview line.
var emojiNames = func() map[string]string {
	names := make(map[string]string, len(emojiAll))
	for _, e := range emojiAll {
		names[e.char] = e.name
	}
	return names
}()

const (
	emojiCellWidth   = 4  // space, two-column emoji, space
	emojiMaxCols     = 16 // wider grids are hard to scan
	emojiChromeLines = 3  // tabs, title or search, preview
	maxRecentEmoji   = 32
	recentEmojiPref  = "emoji_recent"
)

// defaultRecentEmoji fills Recent before anything has been picked.
var defaultRecentEmoji = []string{"👍", "❤️", "😂", "😮", "😢", "🙏", "🎉", "🔥", "😊", "👏", "😍", "🤔"}

// emojiPicker is the state of an open emoji picker.
type emojiPicker struct {
	reaction bool // react to m.reactionTarget instead of typing
	tab      int
	query    string
	cursor   int // index into items()
	scroll   int // first grid row shown
}

// emojiItems lists what the picker shows: search results across every
// category, or the current tab.
func (m Model) emojiItems() []emojiEntry {
	p := m.emojiPick
	if p == nil {
		return nil
	}
	if q := strings.TrimSpace(p.query); q != "" {
		return searchEmoji(q)
	}
	if p.tab == 0 {
		items := make([]emojiEntry, 0, len(m.recentEmoji))
		for _, char := range m.recentEmoji {
			items = append(items, emojiEntry{char: char, name: emojiNames[char]})
		}
		return items
	}
	return emojiTabs[p.tab].items
}

// searchEmoji finds emoji whose name contains every query word. An exact
// name comes first, then names starting with the query, then names with a
// word starting with it, then the rest, each in picker order.
func searchEmoji(query string) []emojiEntry {
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	type hit struct {
		entry emojiEntry
		rank  int
		order int
	}
	var hits []hit
	for i, e := range emojiAll {
		name := strings.ToLower(e.name)
		all := true
		for _, w := range words {
			if !strings.Contains(name, w) {
				all = false
				break
			}
		}
		if !all {
			continue
		}
		rank := 3
		switch {
		case name == query:
			rank = 0
		case strings.HasPrefix(name, query):
			rank = 1
		case strings.Contains(" "+name, " "+words[0]):
			rank = 2
		}
		hits = append(hits, hit{e, rank, i})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		return hits[i].order < hits[j].order
	})
	out := make([]emojiEntry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}

// emojiCols is how many emoji fit in one grid row. Some columns stay free at
// the right: emojiCell keeps a too-wide glyph from pushing the row, but the
// last glyph itself can still spill a few columns past its cell.
func (m Model) emojiCols() int {
	cols := (m.paneWidth() - 10) / emojiCellWidth
	return max(4, min(emojiMaxCols, cols))
}

// emojiGridRows is how many grid rows fit in the chat body.
func (m Model) emojiGridRows() int {
	return max(1, m.chatLineBudget()-emojiChromeLines)
}

// loadRecentEmoji reads the Recent tab once per run.
func (m *Model) loadRecentEmoji() {
	if m.recentLoaded {
		return
	}
	m.recentLoaded = true
	if m.store != nil {
		if saved, err := m.store.Pref(recentEmojiPref); err == nil && saved != "" {
			m.recentEmoji = strings.Fields(saved)
		}
	}
	if len(m.recentEmoji) == 0 {
		m.recentEmoji = append([]string(nil), defaultRecentEmoji...)
	}
}

// rememberEmoji moves an emoji to the front of Recent and saves the list.
func (m *Model) rememberEmoji(char string) {
	m.loadRecentEmoji()
	recent := []string{char}
	for _, e := range m.recentEmoji {
		if e != char && len(recent) < maxRecentEmoji {
			recent = append(recent, e)
		}
	}
	m.recentEmoji = recent
	if m.store != nil {
		_ = m.store.SetPref(recentEmojiPref, strings.Join(recent, " "))
	}
}

// openEmojiPicker opens the picker on the Recent tab.
func (m *Model) openEmojiPicker(reaction bool) {
	m.loadRecentEmoji()
	m.emojiPick = &emojiPicker{reaction: reaction}
	m.statusMessage = ""
}

// closeEmojiPicker closes the picker. A reaction picker returns to /react.
func (m *Model) closeEmojiPicker() {
	m.emojiPick = nil
}

// emojiSetTab switches category and clears the search.
func (m *Model) emojiSetTab(tab int) {
	p := m.emojiPick
	n := len(emojiTabs)
	p.tab = ((tab % n) + n) % n
	p.query = ""
	p.cursor, p.scroll = 0, 0
}

// emojiKeepCursor clamps the cursor and scrolls just enough to show its row.
func (m *Model) emojiKeepCursor() {
	p := m.emojiPick
	if p == nil {
		return
	}
	n := len(m.emojiItems())
	p.cursor = max(0, min(p.cursor, n-1))
	cols, rows := m.emojiCols(), m.emojiGridRows()
	row := p.cursor / cols
	if row < p.scroll {
		p.scroll = row
	}
	if row >= p.scroll+rows {
		p.scroll = row - rows + 1
	}
	totalRows := (n + cols - 1) / cols
	p.scroll = max(0, min(p.scroll, totalRows-rows))
}

// chooseEmoji types the highlighted emoji into the composer, or sends it as
// a reaction. The composer picker stays open, like WhatsApp's.
func (m *Model) chooseEmoji() bubbletea.Cmd {
	p := m.emojiPick
	items := m.emojiItems()
	if p == nil || p.cursor >= len(items) {
		return nil
	}
	char := items[p.cursor].char
	m.rememberEmoji(char)
	if !p.reaction {
		wasBottom := m.chatScroll >= m.maxChatScroll()
		m.appendInput(char)
		if wasBottom {
			m.chatScroll = m.maxChatScroll()
		}
		return nil
	}
	m.closeEmojiPicker()
	return m.reactWith(char)
}

// reactWith sends emoji as the reaction to the /react target, removing it
// instead when it is already our reaction.
func (m *Model) reactWith(emoji string) bubbletea.Cmd {
	if m.reactionTarget < 0 || m.reactionTarget >= len(m.chatMessages) {
		m.reacting = false
		m.statusMessage = "No message to react to"
		return nil
	}
	target := m.chatMessages[m.reactionTarget]
	send := emoji
	if target.Reactions[m.ownUser()] == emoji {
		send = ""
	}
	m.chatScroll = m.reactionTarget
	m.reacting = false
	m.statusMessage = "Reacting..."
	return m.sendReactionCmd(target, send)
}

// handleEmojiKey handles keys while the picker is open.
func (m *Model) handleEmojiKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	p := m.emojiPick
	cols := m.emojiCols()
	switch msg.Type {
	case bubbletea.KeyEsc, bubbletea.KeyCtrlE:
		m.closeEmojiPicker()
		return nil
	case bubbletea.KeyEnter:
		return m.chooseEmoji()
	case bubbletea.KeyLeft:
		p.cursor--
	case bubbletea.KeyRight:
		p.cursor++
	case bubbletea.KeyUp:
		if p.cursor >= cols {
			p.cursor -= cols
		}
	case bubbletea.KeyDown:
		if n := len(m.emojiItems()); p.cursor+cols < n {
			p.cursor += cols
		} else if p.cursor/cols < (n-1)/cols {
			p.cursor = n - 1 // last, shorter row
		}
	case bubbletea.KeyPgUp:
		p.cursor -= cols * m.emojiGridRows()
	case bubbletea.KeyPgDown:
		p.cursor += cols * m.emojiGridRows()
	case bubbletea.KeyHome:
		p.cursor = 0
	case bubbletea.KeyEnd:
		p.cursor = len(m.emojiItems()) - 1
	case bubbletea.KeyTab:
		m.emojiSetTab(p.tab + 1)
	case bubbletea.KeyShiftTab:
		m.emojiSetTab(p.tab - 1)
	case bubbletea.KeyBackspace:
		if runes := []rune(p.query); len(runes) > 0 {
			p.query = string(runes[:len(runes)-1])
			p.cursor, p.scroll = 0, 0
		} else if !p.reaction {
			m.deleteInputRune() // take back the last emoji typed
		}
	case bubbletea.KeyCtrlU:
		p.query = ""
		p.cursor, p.scroll = 0, 0
	case bubbletea.KeySpace:
		if p.query != "" {
			p.query += " "
		}
	case bubbletea.KeyRunes:
		p.query += strings.ToLower(typedText(msg.Runes))
		p.cursor, p.scroll = 0, 0
	}
	m.emojiKeepCursor()
	return nil
}

// emojiCellAt maps a body-relative click to a tab (row 0) or grid item.
func (m Model) emojiCellAt(relY, x int) (tab, item int) {
	tab, item = -1, -1
	if x < 1 {
		return
	}
	col := (x - 1) / emojiCellWidth
	switch {
	case relY == 0:
		if col < len(emojiTabs) {
			tab = col
		}
	case relY >= 2 && relY < 2+m.emojiGridRows():
		if col < m.emojiCols() {
			i := (m.emojiPick.scroll+relY-2)*m.emojiCols() + col
			if i < len(m.emojiItems()) {
				item = i
			}
		}
	}
	return
}

// handleEmojiMouse lets a click pick a tab or an emoji and the wheel scroll.
func (m *Model) handleEmojiMouse(msg bubbletea.MouseMsg) bubbletea.Cmd {
	p := m.emojiPick
	cols := m.emojiCols()
	switch msg.Button {
	case bubbletea.MouseButtonWheelUp:
		p.cursor = max(0, p.cursor-cols)
		m.emojiKeepCursor()
		return nil
	case bubbletea.MouseButtonWheelDown:
		p.cursor = min(len(m.emojiItems())-1, p.cursor+cols)
		m.emojiKeepCursor()
		return nil
	case bubbletea.MouseButtonLeft:
		if msg.Action != bubbletea.MouseActionPress {
			return nil
		}
	default:
		return nil
	}
	tab, item := m.emojiCellAt(msg.Y-m.chatBodyTopRow(), msg.X)
	switch {
	case tab >= 0:
		m.emojiSetTab(tab)
	case item >= 0:
		p.cursor = item
		return m.chooseEmoji()
	}
	return nil
}

// renderEmojiPicker draws the picker in exactly budget rows.
func (m Model) renderEmojiPicker(budget int) string {
	p := m.emojiPick
	if p == nil || budget <= 0 {
		return ""
	}
	width := m.paneWidth()
	items := m.emojiItems()
	cols, rows := m.emojiCols(), m.emojiGridRows()
	searching := strings.TrimSpace(p.query) != ""

	// Tabs, with the current one on the accent. While searching none is lit.
	var tabs strings.Builder
	tabs.WriteString(" ")
	for i, tab := range emojiTabs {
		var bg lipgloss.Color
		if i == p.tab && !searching {
			bg = colorAccent
		}
		tabs.WriteString(emojiCell(1+i*emojiCellWidth, tab.icon, bg))
	}
	tabs.WriteString(cursorColumn(1 + len(emojiTabs)*emojiCellWidth))
	verb := "Insert"
	if p.reaction {
		verb = "React"
	}
	tabLine := padBetween(tabs.String(), mutedStyle.Render(verb+" an emoji")+" ", width)

	var title string
	if searching {
		count := countOf(len(items), "result")
		title = padBetween(" "+secondaryStyle.Render("Search ")+normalStyle.Render(p.query)+accentStyle.Render("▏"),
			mutedStyle.Render(count)+" ", width)
	} else {
		title = padBetween(" "+sectionStyle.Render(strings.ToUpper(emojiTabs[p.tab].title)),
			mutedStyle.Render("Type to search")+" ", width)
	}
	lines := []string{tabLine, title}

	if len(items) == 0 {
		lines = append(lines, " "+mutedStyle.Render("No emoji found"))
	}
	for r := 0; r < rows && len(items) > 0; r++ {
		start := (p.scroll + r) * cols
		if start >= len(items) {
			break
		}
		var row strings.Builder
		row.WriteString(" ")
		end := min(start+cols, len(items))
		for i := start; i < end; i++ {
			var bg lipgloss.Color
			if i == p.cursor {
				bg = colorSelectionBar
			}
			row.WriteString(emojiCell(1+(i-start)*emojiCellWidth, items[i].char, bg))
		}
		row.WriteString(cursorColumn(1 + (end-start)*emojiCellWidth))
		lines = append(lines, row.String())
	}
	for len(lines) < budget-1 {
		lines = append(lines, "")
	}

	preview := ""
	if p.cursor < len(items) {
		e := items[p.cursor]
		preview = " " + emojiCell(1, e.char, "") + cursorColumn(1+emojiCellWidth) + " " +
			secondaryStyle.Render(truncate(e.name, max(4, width-8)))
	}
	lines = append(lines, preview)
	if len(lines) > budget {
		lines = lines[:budget] // very short terminals lose the preview first
	}
	return strings.Join(lines, "\n")
}

// Terminals disagree about how wide many emoji are. foot's default, for one,
// adds up the parts of a sequence, so 🐈‍⬛ takes four columns and ❤️‍🔥 three,
// while ❤️ and ☺️ take one; lipgloss counts all of them as two. Every body
// row is padded to the full width, so a single wider glyph would wrap the
// row and scroll the whole screen. emojiCell pins each emoji to its own
// columns instead, and rows end with cursorColumn back at the measured
// width, so lipgloss and the terminal always agree on where the row ends.

// cursorColumn moves the cursor to a 0-based column (CSI n G). It has no
// width for lipgloss, so it must point where the measured text already is.
func cursorColumn(col int) string {
	return fmt.Sprintf("\x1b[%dG", col+1)
}

// emojiCell draws one emojiCellWidth-wide cell starting at column col: it
// moves there, clears the cell (ECH, in bg when set) so nothing from an
// earlier frame or a too-wide neighbour shows through, then writes the
// emoji after one space. The measured width is always emojiCellWidth.
func emojiCell(col int, char string, bg lipgloss.Color) string {
	text := " " + char
	if w := lipgloss.Width(text); w < emojiCellWidth {
		text += strings.Repeat(" ", emojiCellWidth-w)
	}
	cell := fmt.Sprintf("\x1b[%dX", emojiCellWidth) + text
	if bg != "" {
		probe := lipgloss.NewStyle().Background(bg).Render("x")
		if prefix, _, ok := strings.Cut(probe, "x"); ok && prefix != "" {
			cell = prefix + cell + "\x1b[0m"
		}
	}
	return cursorColumn(col) + cell
}
