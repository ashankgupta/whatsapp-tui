package tui

import (
	"fmt"
	"strings"
	"unicode"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// /find walks the open chat's messages that contain every typed word, and
// /starred walks its starred messages, newest first. Both reuse the message
// pickers' selection view, so the current match is outlined and always on
// screen without changing the body budget. Matching words are highlighted in
// every text bubble while /find is open.

// maxFindHistory caps how much older history a search may load.
const maxFindHistory = 5000

// findWords splits a query into lower-case words.
func findWords(query string) []string {
	return strings.Fields(strings.ToLower(query))
}

// messageMatches reports whether every word appears in the message's text,
// file name or link title.
func messageMatches(msg history.Message, words []string) bool {
	if len(words) == 0 || msg.Text == history.DeletedText {
		return false
	}
	hay := strings.ToLower(msg.Text + "\n" + msg.MediaName + "\n" + msg.PreviewTitle)
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func (m *Model) commandFind(args string) bubbletea.Cmd {
	if !m.requireChat("find") {
		return nil
	}
	words := findWords(args)
	if len(words) == 0 {
		m.statusMessage = "⚠️ Type what to look for: /find words"
		return nil
	}
	m.startFind(strings.Join(words, " "), "match", func(msg history.Message) bool { return messageMatches(msg, words) })
	return nil
}

func (m *Model) commandStarred() bubbletea.Cmd {
	if !m.requireChat("starred") {
		return nil
	}
	m.startFind("", "starred message", func(msg history.Message) bool { return msg.Starred })
	return nil
}

// startFind collects the matches, loading older history when a match is
// older than what the chat shows, and selects the newest.
func (m *Model) startFind(query, noun string, match func(history.Message) bool) {
	m.loadHistoryFor(match)
	var matches []int
	for i, msg := range m.chatMessages {
		if match(msg) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		if query != "" {
			m.statusMessage = fmt.Sprintf("⚠️ No messages contain %q", query)
		} else {
			m.statusMessage = "⚠️ No " + noun + "s in this chat"
		}
		return
	}
	m.finding, m.findQuery, m.findNoun = true, query, noun
	m.findMatches, m.findPos = matches, len(matches)-1
	m.findScroll = m.chatScroll
	m.showFindStatus()
}

// loadHistoryFor reloads the chat with older messages when the oldest match
// in the whole history is older than the loaded ones.
func (m *Model) loadHistoryFor(match func(history.Message) bool) {
	if m.store == nil || len(m.chatMessages) == 0 {
		return
	}
	all, err := m.store.AllMessages(m.activeChat)
	if err != nil || len(all) <= len(m.chatMessages) {
		return
	}
	oldest := -1
	for i, msg := range all {
		if match(msg) {
			oldest = i
			break
		}
	}
	firstLoaded := len(all) - len(m.chatMessages)
	if oldest < 0 || oldest >= firstLoaded {
		return
	}
	from := max(oldest, len(all)-maxFindHistory)
	wasBottom := m.chatScroll >= m.maxChatScroll()
	m.chatMessages = all[from:]
	if wasBottom {
		m.chatScroll = m.maxChatScroll()
	}
}

func (m *Model) showFindStatus() {
	label := strings.ToUpper(m.findNoun[:1]) + m.findNoun[1:]
	status := fmt.Sprintf("%s %d of %d", label, m.findPos+1, len(m.findMatches))
	if m.findQuery != "" {
		status += fmt.Sprintf(" for %q", m.findQuery)
	}
	m.statusMessage = status
}

// closeFind leaves find mode. keep stays on the current match; otherwise the
// chat goes back to where it was.
func (m *Model) closeFind(keep bool) {
	if keep && m.findPos >= 0 && m.findPos < len(m.findMatches) {
		m.scrollToMessage(m.findMatches[m.findPos])
	} else {
		m.chatScroll = m.findScroll
	}
	m.finding = false
	m.findQuery, m.findMatches = "", nil
	m.statusMessage = ""
}

// handleFindKey: ↑/k/n older match, ↓/j/N newer, Enter stays, Esc returns.
func (m *Model) handleFindKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	switch msg.String() {
	case "up", "k", "n":
		if m.findPos > 0 {
			m.findPos--
		}
	case "down", "j", "N":
		if m.findPos < len(m.findMatches)-1 {
			m.findPos++
		}
	case "home", "g":
		m.findPos = 0
	case "end", "G":
		m.findPos = len(m.findMatches) - 1
	case "enter":
		m.closeFind(true)
		return nil
	case "esc", "q":
		m.closeFind(false)
		return nil
	}
	m.showFindStatus()
	return nil
}

// highlightWords renders every case-insensitive occurrence of the words in
// the accent match style. The text is plain; styling is added around runs,
// so lipgloss can still wrap it.
func highlightWords(text string, words []string) string {
	if len(words) == 0 || text == "" {
		return text
	}
	runes := []rune(text)
	lower := []rune(strings.ToLower(text))
	if len(lower) != len(runes) {
		// Lower-casing changed the length (rare scripts): skip highlighting
		// rather than misplace it.
		return text
	}
	marked := make([]bool, len(runes))
	for _, w := range words {
		needle := []rune(w)
		for i := 0; i+len(needle) <= len(lower); i++ {
			if string(lower[i:i+len(needle)]) == w {
				for j := i; j < i+len(needle); j++ {
					marked[j] = true
				}
			}
		}
	}
	var b strings.Builder
	for i := 0; i < len(runes); {
		j := i
		for j < len(runes) && marked[j] == marked[i] && (runes[j] != '\n' || !marked[i]) {
			j++
		}
		if j == i { // a newline inside a marked run
			b.WriteRune(runes[i])
			i++
			continue
		}
		chunk := string(runes[i:j])
		if marked[i] && strings.IndexFunc(chunk, func(r rune) bool { return !unicode.IsSpace(r) }) >= 0 {
			b.WriteString(matchStyle.Render(chunk))
		} else {
			b.WriteString(chunk)
		}
		i = j
	}
	return b.String()
}
