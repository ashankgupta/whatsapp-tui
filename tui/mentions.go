package tui

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// @mentions in groups. Typing "@" and letters in a group shows matching
// members over the bottom rows of the chat body (so no layout budget
// changes); ↑↓ choose, Tab or Enter insert "@Name ", Esc hides the list.
// The draft remembers which @Name means which member. On send each one
// becomes "@<user>" in the text and the member's JID goes in
// ContextInfo.MentionedJID, which is what makes WhatsApp notify them and
// show the name. Received "@<digits>" is shown as "@Name".

const maxMentionRows = 5

// mentionToken matches "@" followed by digits, as WhatsApp sends mentions.
var mentionToken = regexp.MustCompile(`@(\d{5,20})\b`)

type mentionState struct {
	cursor int
	hidden string // the query Esc hid the list for
}

// mentionQuery returns the text typed after an "@" at the end of the
// current composer line, when that "@" starts a word.
func (m Model) mentionQuery() (string, bool) {
	if !isGroupKey(m.activeChat) || m.currentLine >= len(m.messageLines) {
		return "", false
	}
	line := m.messageLines[m.currentLine]
	at := strings.LastIndex(line, "@")
	if at < 0 {
		return "", false
	}
	if at > 0 {
		prev := []rune(line[:at])
		if !unicode.IsSpace(prev[len(prev)-1]) {
			return "", false
		}
	}
	query := line[at+1:]
	if strings.ContainsAny(query, " \t@") || len([]rune(query)) > 30 {
		return "", false
	}
	return query, true
}

// mentionCandidates are the group's members that match what was typed:
// names starting with it first, then names with a word starting with it.
func (m *Model) mentionCandidates() []whatsapp.GroupMember {
	query, ok := m.mentionQuery()
	if !ok || m.mention.hidden == "@"+query {
		return nil
	}
	g, ok := m.groups[m.activeChat]
	if !ok {
		return nil
	}
	q := strings.ToLower(query)
	type ranked struct {
		p    whatsapp.GroupMember
		rank int
		name string
	}
	var out []ranked
	for _, p := range g.Members {
		if p.Key == m.ownUser() {
			continue
		}
		name := m.chatName(p.Key)
		lower := strings.ToLower(strings.TrimPrefix(name, "~ "))
		rank := -1
		switch {
		case q == "" || strings.HasPrefix(lower, q):
			rank = 0
		case strings.Contains(" "+lower, " "+q):
			rank = 1
		case strings.Contains(p.Key, q):
			rank = 2
		}
		if rank >= 0 {
			if name == p.Key {
				rank += 3 // people without a name go after named ones
			}
			out = append(out, ranked{p, rank, lower})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].rank != out[j].rank {
			return out[i].rank < out[j].rank
		}
		return out[i].name < out[j].name
	})
	members := make([]whatsapp.GroupMember, len(out))
	for i, r := range out {
		members[i] = r.p
	}
	return members
}

// mentionLabel is the name inserted for a member: their name without the
// "~ " push-name marker, or their number.
func (m *Model) mentionLabel(p whatsapp.GroupMember) string {
	name := strings.TrimPrefix(m.chatName(p.Key), "~ ")
	if name == "" || strings.Contains(name, "@") {
		return p.Key
	}
	return name
}

// handleMentionKey handles keys while suggestions show. handled is false
// for keys that should reach the composer.
func (m *Model) handleMentionKey(msg bubbletea.KeyMsg) (handled bool) {
	list := m.mentionCandidates()
	if len(list) == 0 {
		return false
	}
	switch msg.Type {
	case bubbletea.KeyUp:
		m.mention.cursor = max(0, m.mention.cursor-1)
	case bubbletea.KeyDown:
		m.mention.cursor = min(len(list)-1, m.mention.cursor+1)
	case bubbletea.KeyTab, bubbletea.KeyEnter:
		m.insertMention(list[min(m.mention.cursor, len(list)-1)])
	case bubbletea.KeyEsc:
		query, _ := m.mentionQuery()
		m.mention.hidden = "@" + query
	default:
		return false
	}
	return true
}

// insertMention replaces the typed "@query" with "@Name " and remembers it.
func (m *Model) insertMention(p whatsapp.GroupMember) {
	line := m.messageLines[m.currentLine]
	at := strings.LastIndex(line, "@")
	label := m.mentionLabel(p)
	m.messageLines[m.currentLine] = line[:at] + "@" + label + " "
	if m.draftMentions == nil {
		m.draftMentions = map[string]string{}
	}
	m.draftMentions["@"+label] = p.JID
	m.mention = mentionState{}
}

// expandMentions turns each remembered "@Name" in text into "@<user>".
// Longer names go first so "@Ann Lee" wins over "@Ann".
func (m Model) expandMentions(text string) string {
	for _, label := range m.mentionLabels() {
		jid := m.draftMentions[label]
		user, _, _ := strings.Cut(jid, "@")
		text = strings.ReplaceAll(text, label, "@"+user)
	}
	return text
}

// captionMentions lists the JIDs mentioned in text, before expansion.
func (m Model) captionMentions(text string) []string {
	var jids []string
	seen := map[string]bool{}
	for _, label := range m.mentionLabels() {
		jid := m.draftMentions[label]
		if strings.Contains(text, label) && !seen[jid] {
			seen[jid] = true
			jids = append(jids, jid)
			text = strings.ReplaceAll(text, label, "")
		}
	}
	return jids
}

func (m Model) mentionLabels() []string {
	labels := make([]string, 0, len(m.draftMentions))
	for label := range m.draftMentions {
		labels = append(labels, label)
	}
	sort.Slice(labels, func(i, j int) bool { return len(labels[i]) > len(labels[j]) })
	return labels
}

// mentionContext is the ContextInfo for mentioned JIDs, or nil.
func mentionContext(jids []string) *waE2E.ContextInfo {
	if len(jids) == 0 {
		return nil
	}
	return &waE2E.ContextInfo{MentionedJID: jids}
}

// showMentions replaces "@<digits>" with "@Name" for known people. In
// groups that address members by LID the digits are a LID, so members are
// checked first.
func (m Model) showMentions(text string) string {
	if !strings.Contains(text, "@") {
		return text
	}
	g := m.groups[m.activeChat]
	return mentionToken.ReplaceAllStringFunc(text, func(tok string) string {
		digits := tok[1:]
		key := digits
		for _, p := range g.Members {
			if user, _, _ := strings.Cut(p.JID, "@"); user == digits {
				key = p.Key
				break
			}
		}
		if key == m.ownUser() {
			return "@You"
		}
		if name := m.chatName(key); name != key && !strings.Contains(name, "@") {
			return "@" + strings.TrimPrefix(name, "~ ")
		}
		return tok
	})
}

// renderMentionOverlay draws the suggestions over the last rows of body.
func (m Model) renderMentionOverlay(body string, budget int) string {
	list := m.mentionCandidates()
	if len(list) == 0 {
		return body
	}
	rows := min(len(list), maxMentionRows, max(1, budget-1))
	cursor := min(m.mention.cursor, len(list)-1)
	start := max(0, min(cursor-rows+1, len(list)-rows))
	width := min(48, max(20, m.terminalWidth-4))
	box := []string{" " + mutedStyle.Render(truncate("Mention  ·  Tab insert  ·  Esc hide", width-2))}
	for i := start; i < start+rows; i++ {
		p := list[i]
		name := m.mentionLabel(p)
		meta := ""
		if !strings.Contains(p.Key, "@") && name != p.Key {
			meta = "+" + p.Key
		}
		bar, style := " ", normalStyle
		if i == cursor {
			bar, style = selectionMarkerStyle.Render("▌"), titleStyle
		}
		line := padBetween(bar+" "+style.Render(truncate("@"+name, width-lipgloss.Width(meta)-5)), mutedStyle.Render(meta)+" ", width)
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
