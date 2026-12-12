package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The /file picker browses local folders inside the chat body, in place of
// the message list, so it adds no chrome rows. The attach input line doubles
// as its filter: typing narrows the listing, and a typed or pasted path
// (anything with a separator, ~ or file://) is honoured on Enter as before.

// pickEntry is one row of a folder listing.
type pickEntry struct {
	name    string
	isDir   bool
	parent  bool // the ".." row
	size    int64
	modTime time.Time
}

// filePicker is the state of an open /file browser.
type filePicker struct {
	dir     string
	entries []pickEntry // sorted, hidden files included
	loading bool
	err     error
	cursor  int      // index into visible()
	scroll  int      // first visible row
	marked  []string // absolute paths marked with Tab; kept across folders
}

// pickDirMsg delivers a folder listing read in the background.
type pickDirMsg struct {
	dir     string
	entries []pickEntry
	err     error
}

// pickerHeaderLines are the folder line and the blank line under it.
const pickerHeaderLines = 2

// loadPickDirCmd reads a folder off the Update goroutine: network mounts
// and huge folders can be slow.
func loadPickDirCmd(dir string) bubbletea.Cmd {
	return func() bubbletea.Msg {
		entries, err := readPickDir(dir)
		return pickDirMsg{dir: dir, entries: entries, err: err}
	}
}

// readPickDir lists dir with folders first, then files, by name.
// Symlinks are followed so a link to a folder can be opened.
func readPickDir(dir string) ([]pickEntry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]pickEntry, 0, len(des))
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue
		}
		if hiddenFile(info) {
			continue // Windows hidden/system attribute (desktop.ini, NTUSER.DAT)
		}
		// Follow symlinks and Windows junctions. Legacy junctions such as
		// "My Documents" deny access and drop out here.
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			target, err := os.Stat(filepath.Join(dir, de.Name()))
			if err != nil {
				continue // broken link
			}
			info = target
		}
		// Go reports OneDrive "online-only" files as ModeIrregular; they are
		// ordinary files to the user and download when read, so keep them.
		// Only pipes, sockets and devices are left out.
		if info.Mode()&(os.ModeNamedPipe|os.ModeSocket|os.ModeDevice) != 0 {
			continue
		}
		entries = append(entries, pickEntry{
			name:    de.Name(),
			isDir:   info.IsDir(),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.isDir != b.isDir {
			return a.isDir
		}
		al, bl := strings.ToLower(a.name), strings.ToLower(b.name)
		if al != bl {
			return al < bl
		}
		return a.name < b.name
	})
	return entries, nil
}

// visible returns the rows shown for a filter. Hidden files appear only when
// the filter itself starts with a dot. Name-prefix matches come before
// matches inside the name. The ".." row shows only with no filter.
func (p *filePicker) visible(filter string) []pickEntry {
	filter = strings.ToLower(strings.TrimSpace(filter))
	showHidden := strings.HasPrefix(filter, ".")
	var prefix, inside []pickEntry
	if filter == "" {
		if parent := filepath.Dir(p.dir); parent != p.dir {
			prefix = append(prefix, pickEntry{name: "..", isDir: true, parent: true})
		}
	}
	for _, e := range p.entries {
		if strings.HasPrefix(e.name, ".") && !showHidden {
			continue
		}
		name := strings.ToLower(e.name)
		switch {
		case filter == "" || strings.HasPrefix(name, filter):
			prefix = append(prefix, e)
		case strings.Contains(name, filter):
			inside = append(inside, e)
		}
	}
	return append(prefix, inside...)
}

// looksLikePath reports whether the attach input is a path to resolve
// rather than a filter for the current folder.
func looksLikePath(input string) bool {
	input = strings.Trim(strings.TrimSpace(input), `"'`)
	return input == "~" || input == ".." ||
		strings.HasPrefix(input, "file://") ||
		strings.ContainsRune(input, '/') ||
		strings.ContainsRune(input, filepath.Separator) ||
		filepath.IsAbs(input) ||
		filepath.VolumeName(input) != "" // "D:" on Windows
}

// pickerStartDir is where a new picker opens: the folder used last in this
// session, else the home folder, else the current folder.
func (m Model) pickerStartDir() string {
	if m.lastPickDir != "" {
		if info, err := os.Stat(m.lastPickDir); err == nil && info.IsDir() {
			return m.lastPickDir
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// openFilePicker starts the /file browser in dir.
func (m *Model) openFilePicker(dir string) bubbletea.Cmd {
	m.attaching = true
	m.attachInput = ""
	m.filePick = &filePicker{dir: dir, loading: true}
	m.statusMessage = ""
	return loadPickDirCmd(dir)
}

// pickerChangeDir moves the open picker to dir and clears the filter.
// focus names an entry to select once the listing arrives (the folder we
// came up from), or is empty.
func (m *Model) pickerChangeDir(dir, focus string) bubbletea.Cmd {
	if m.filePick == nil {
		return nil
	}
	m.attachInput = ""
	m.filePick = &filePicker{dir: dir, loading: true}
	m.pickFocus = focus
	return loadPickDirCmd(dir)
}

// closeFilePicker leaves attach mode.
func (m *Model) closeFilePicker() {
	if m.filePick != nil && m.filePick.err == nil {
		m.lastPickDir = m.filePick.dir
	}
	m.attaching = false
	m.attachInput = ""
	m.filePick = nil
	m.pickFocus = ""
}

// handlePickDir applies a folder listing if it is still the one wanted.
func (m *Model) handlePickDir(msg pickDirMsg) {
	p := m.filePick
	if p == nil || p.dir != msg.dir {
		return
	}
	p.loading = false
	p.err = msg.err
	p.entries = msg.entries
	p.cursor, p.scroll = 0, 0
	if m.pickFocus != "" {
		for i, e := range p.visible(m.attachInput) {
			if e.name == m.pickFocus {
				p.cursor = i
				break
			}
		}
		m.pickFocus = ""
	}
	m.pickerKeepCursor()
}

// pickerRows is how many listing rows fit in the chat body.
func (m Model) pickerRows() int {
	return max(1, m.chatLineBudget()-pickerHeaderLines)
}

// pickerKeepCursor clamps the cursor and scrolls just enough to show it.
func (m *Model) pickerKeepCursor() {
	p := m.filePick
	if p == nil {
		return
	}
	n := len(p.visible(m.attachInput))
	if p.cursor >= n {
		p.cursor = n - 1
	}
	if p.cursor < 0 {
		p.cursor = 0
	}
	rows := m.pickerRows()
	if p.cursor < p.scroll {
		p.scroll = p.cursor
	}
	if p.cursor >= p.scroll+rows {
		p.scroll = p.cursor - rows + 1
	}
	if p.scroll > max(0, n-rows) {
		p.scroll = max(0, n-rows)
	}
	if p.scroll < 0 {
		p.scroll = 0
	}
}

// pickerFilterChanged resets the selection after the filter text changes.
func (m *Model) pickerFilterChanged() {
	if m.filePick != nil {
		m.filePick.cursor, m.filePick.scroll = 0, 0
	}
}

// pickerParent moves up one folder, keeping the folder we left selected.
func (m *Model) pickerParent() bubbletea.Cmd {
	p := m.filePick
	if p == nil {
		return nil
	}
	parent := filepath.Dir(p.dir)
	if parent == p.dir {
		return nil
	}
	return m.pickerChangeDir(parent, filepath.Base(p.dir))
}

// pickerEnter opens the selected folder or sends the selected file. A typed
// path wins over the listing, so pasting a full path still works.
func (m *Model) pickerEnter() bubbletea.Cmd {
	p := m.filePick
	if p == nil {
		return nil
	}
	if looksLikePath(m.attachInput) {
		path, err := expandLocalPath(m.attachInput, p.dir)
		if err != nil {
			m.statusMessage = "❌ " + err.Error()
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			m.statusMessage = "❌ " + err.Error()
			return nil
		}
		if info.IsDir() {
			return m.pickerChangeDir(path, "")
		}
		return m.pickerSend(path)
	}
	if p.loading {
		return nil
	}
	rows := p.visible(m.attachInput)
	if len(rows) == 0 || p.cursor >= len(rows) {
		m.statusMessage = "⚠️ No file matches " + fmt.Sprintf("%q", strings.TrimSpace(m.attachInput))
		return nil
	}
	e := rows[p.cursor]
	if e.parent {
		return m.pickerParent()
	}
	path := filepath.Join(p.dir, e.name)
	if e.isDir {
		return m.pickerChangeDir(path, "")
	}
	return m.pickerSend(path)
}

// pickerOpenSelected enters the selected folder (→ key); files are left
// alone so a stray arrow never sends anything.
func (m *Model) pickerOpenSelected() bubbletea.Cmd {
	p := m.filePick
	if p == nil || p.loading {
		return nil
	}
	rows := p.visible(m.attachInput)
	if p.cursor >= len(rows) || !rows[p.cursor].isDir {
		return nil
	}
	if rows[p.cursor].parent {
		return m.pickerParent()
	}
	return m.pickerChangeDir(filepath.Join(p.dir, rows[p.cursor].name), "")
}

// pickerSend closes the picker and uploads path to the open chat.
// pickerSend stages the marked files, or this one when none are marked,
// for the caption step.
func (m *Model) pickerSend(path string) bubbletea.Cmd {
	paths := []string{path}
	if m.filePick != nil && len(m.filePick.marked) > 0 {
		paths = m.filePick.marked
	}
	m.stageFiles(paths)
	return nil
}

// handlePickerKey handles keys while the /file picker is open.
func (m *Model) handlePickerKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	p := m.filePick
	switch msg.Type {
	case bubbletea.KeyEsc:
		wasBottom := m.chatScroll >= m.maxChatScroll()
		m.closeFilePicker()
		m.statusMessage = "File attach cancelled"
		if wasBottom {
			m.chatScroll = m.maxChatScroll()
		}
		return nil
	case bubbletea.KeyEnter:
		return m.pickerEnter()
	case bubbletea.KeyTab:
		m.pickerToggleMark()
	case bubbletea.KeyUp:
		p.cursor--
	case bubbletea.KeyDown:
		p.cursor++
	case bubbletea.KeyPgUp:
		p.cursor -= m.pickerRows()
	case bubbletea.KeyPgDown:
		p.cursor += m.pickerRows()
	case bubbletea.KeyHome:
		p.cursor = 0
	case bubbletea.KeyEnd:
		p.cursor = len(p.visible(m.attachInput)) - 1
	case bubbletea.KeyLeft:
		return m.pickerParent()
	case bubbletea.KeyRight:
		return m.pickerOpenSelected()
	case bubbletea.KeyBackspace:
		runes := []rune(m.attachInput)
		if len(runes) == 0 {
			return m.pickerParent()
		}
		m.attachInput = string(runes[:len(runes)-1])
		m.pickerFilterChanged()
	case bubbletea.KeyCtrlU:
		m.attachInput = ""
		m.pickerFilterChanged()
	case bubbletea.KeySpace:
		m.attachInput += " "
		m.pickerFilterChanged()
	case bubbletea.KeyRunes:
		m.attachInput += typedText(msg.Runes)
		m.pickerFilterChanged()
	}
	m.pickerKeepCursor()
	return nil
}

// humanSize formats a byte count compactly: 940 B, 12 KB, 3.4 MB.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n) / unit
	i := 0
	for v >= unit && i < len(units)-1 {
		v /= unit
		i++
	}
	if v < 10 {
		return fmt.Sprintf("%.1f %s", v, units[i])
	}
	return fmt.Sprintf("%.0f %s", v, units[i])
}

// displayDir shortens the home folder to ~ for the picker header.
func displayDir(dir string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if dir == home {
			return "~"
		}
		if rel, err := filepath.Rel(home, dir); err == nil && !strings.HasPrefix(rel, "..") {
			return "~" + string(filepath.Separator) + rel
		}
	}
	return dir
}

// renderFilePicker draws the folder listing in exactly budget rows, in place
// of the chat messages.
func (m Model) renderFilePicker(budget int) string {
	p := m.filePick
	if p == nil || budget <= 0 {
		return ""
	}
	width := m.paneWidth()
	rowWidth := max(10, width-2) // marker + space
	filter := strings.TrimSpace(m.attachInput)
	rows := p.visible(filter)

	count := ""
	switch {
	case p.loading:
		count = "loading…"
	case p.err == nil:
		files := 0
		for _, e := range rows {
			if !e.isDir {
				files++
			}
		}
		count = countOf(len(rows)-files-boolInt(len(rows) > 0 && rows[0].parent), "folder") + " · " + countOf(files, "file")
	}
	if len(p.marked) > 0 {
		count = accentBoldStyle.Render(fmt.Sprintf("%d marked", len(p.marked))) + mutedStyle.Render(" · "+count)
	}
	title := " " + accentBoldStyle.Render("Send a file") + mutedStyle.Render("  in  ")
	dirWidth := max(4, width-lipgloss.Width(title)-lipgloss.Width(count)-3)
	header := padBetween(title+secondaryStyle.Render(truncateLeft(displayDir(p.dir), dirWidth)), mutedStyle.Render(count)+" ", width)
	lines := []string{header, ""}

	switch {
	case p.err != nil:
		lines = append(lines, " "+errorTextStyle.Render(truncate("Can't open this folder: "+p.err.Error(), rowWidth)),
			" "+mutedStyle.Render("← or Backspace goes up a folder"))
	case p.loading:
	case len(rows) == 0 && filter != "":
		hint := "Nothing here matches " + fmt.Sprintf("%q", filter)
		if !strings.HasPrefix(filter, ".") {
			hint += " · start with . to include hidden files"
		}
		lines = append(lines, " "+mutedStyle.Render(truncate(hint, rowWidth)))
	case len(rows) == 0:
		lines = append(lines, " "+mutedStyle.Render("This folder is empty"))
	default:
		end := min(len(rows), p.scroll+max(1, budget-pickerHeaderLines))
		for i := p.scroll; i < end; i++ {
			lines = append(lines, m.renderPickRow(rows[i], filter, i == p.cursor, width))
		}
	}

	if len(lines) > budget {
		lines = lines[:budget]
	}
	for len(lines) < budget {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// renderPickRow draws one listing row: marker, name (folders end in / and
// use the accent), and size · modified time on the right.
func (m Model) renderPickRow(e pickEntry, filter string, selected bool, width int) string {
	bar := " "
	if selected {
		bar = selectionMarkerStyle.Render("▌")
	}
	meta := ""
	switch {
	case e.parent:
		meta = "up a folder"
	case e.isDir:
		meta = "folder"
	default:
		meta = humanSize(e.size) + " · " + listTime(e.modTime)
	}
	metaStyle := mutedStyle
	if selected {
		metaStyle = secondaryStyle
	}
	right := metaStyle.Render(meta) + " "
	nameWidth := max(4, width-2-lipgloss.Width(right)-2)

	name := e.name
	base := normalStyle
	if selected {
		base = titleStyle
	}
	if e.isDir {
		name += string(filepath.Separator)
		base = accentBoldStyle
	}
	if !e.isDir && m.filePick != nil && m.filePick.isMarked(filepath.Join(m.filePick.dir, e.name)) {
		name, base = "● "+name, accentBoldStyle
	}
	cell := styledMatch(name, filter, base, nameWidth)
	if e.parent {
		cell = accentBoldStyle.Render("..")
	}
	line := padBetween(bar+" "+cell, right, width)
	if selected {
		line = withBackground(line, colorSelected, width)
	}
	return line
}

// truncateLeft keeps the end of s (the deepest folder names), marking the
// cut with an ellipsis.
func truncateLeft(s string, max int) string {
	if lipgloss.Width(s) <= max || max < 2 {
		return truncate(s, max)
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > max {
		runes = runes[1:]
	}
	return "…" + string(runes)
}

func countOf(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
