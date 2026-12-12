package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The info card is a centered, scrollable card drawn in place of the chat
// body, like the document chooser, so it adds no chrome rows. /info fills it
// with the chat's details (members for groups, fetched in a Cmd) and /act i
// with a message's details: who received and read it, from the receipts
// table that ListenReceipts keeps filled.

type infoCard struct {
	title     string
	lines     []string
	scroll    int
	messageID string // message info: refreshed when a receipt for it arrives
	loading   bool
}

type groupInfoMsg struct {
	chat  string
	group whatsapp.Group
	err   error
}

type receiptEventMsg whatsapp.ReceiptEvent

func (m *Model) closeInfo() { m.info = nil }

// commandInfo shows the open chat's details.
func (m *Model) commandInfo() bubbletea.Cmd {
	if !m.requireChat("info") {
		return nil
	}
	chat := m.activeChat
	if isGroupKey(chat) {
		m.info = &infoCard{title: m.chatName(chat), lines: m.chatInfoLines(chat, nil), loading: true}
		return m.fetchGroupCmd(chat)
	}
	m.info = &infoCard{title: m.chatName(chat), lines: m.chatInfoLines(chat, nil)}
	return nil
}

func isGroupKey(chat string) bool { return strings.HasSuffix(chat, "@g.us") }

// fetchGroupCmd loads a group's details for /info and @mentions.
func (m Model) fetchGroupCmd(chat string) bubbletea.Cmd {
	client := m.client
	return func() bubbletea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		g, err := whatsapp.GroupInfo(ctx, client, chat)
		return groupInfoMsg{chat: chat, group: g, err: err}
	}
}

func (m *Model) handleGroupInfo(msg groupInfoMsg) {
	if msg.err == nil {
		if m.groups == nil {
			m.groups = map[string]whatsapp.Group{}
		}
		m.groups[msg.chat] = msg.group
	}
	if m.info == nil || !m.info.loading || msg.chat != m.activeChat {
		return
	}
	m.info.loading = false
	if msg.err != nil {
		m.info.lines = append(m.info.lines, "", errorTextStyle.Render("Could not load members: "+msg.err.Error()))
		return
	}
	g := msg.group
	m.info.lines = m.chatInfoLines(msg.chat, &g)
}

// chatInfoLines lists what we know about a chat; g adds group details.
func (m *Model) chatInfoLines(chat string, g *whatsapp.Group) []string {
	var lines []string
	add := func(label, value string) {
		if value != "" {
			lines = append(lines, mutedStyle.Render(label+"  ")+value)
		}
	}
	switch {
	case isGroupKey(chat):
		add("Group", "")
		if g != nil {
			if g.Topic != "" {
				lines = append(lines, g.Topic, "")
			}
			if g.Owner != "" {
				add("Created by", m.chatName(g.Owner))
			}
			if !g.Created.IsZero() {
				add("Created", g.Created.Local().Format("2 Jan 2006"))
			}
			if g.Announce {
				add("Messages", "only admins can send")
			}
		}
	case strings.HasSuffix(chat, "@newsletter"):
		add("Channel", chat)
	default:
		add("Phone", "+"+chat)
		if _, saved := m.savedContactName(chat); saved {
			add("Contact", "saved in contacts.json")
		} else {
			add("Contact", "not saved  ·  /name to save")
		}
	}

	var state []string
	if m.isArchived(chat) {
		state = append(state, "archived")
	}
	if s := m.chatSettings(chat); s.Pinned {
		state = append(state, "pinned")
	}
	if s := m.chatSettings(chat); s.Muted(time.Now()) {
		if s.MutedUntil.Equal(whatsapp.MutedForever) || s.MutedUntil.Year() > 9000 {
			state = append(state, "muted")
		} else {
			state = append(state, "muted until "+s.MutedUntil.Format("Mon 2 Jan 15:04"))
		}
	}
	add("Chat", strings.Join(state, "  ·  "))
	if m.store != nil {
		if all, err := m.store.AllMessages(chat); err == nil && len(all) > 0 {
			starred, media := 0, 0
			for _, msg := range all {
				if msg.Starred {
					starred++
				}
				if msg.MediaType != "" {
					media++
				}
			}
			add("History", fmt.Sprintf("%s since %s", countOf(len(all), "message"), all[0].Timestamp.Format("2 Jan 2006")))
			if media > 0 {
				add("Media", countOf(media, "file"))
			}
			if starred > 0 {
				add("Starred", countOf(starred, "message")+"  ·  /starred")
			}
		}
	}

	if g != nil && len(g.Members) > 0 {
		members := append([]whatsapp.GroupMember(nil), g.Members...)
		sort.SliceStable(members, func(i, j int) bool {
			if members[i].Admin != members[j].Admin {
				return members[i].Admin
			}
			return strings.ToLower(m.memberName(members[i])) < strings.ToLower(m.memberName(members[j]))
		})
		lines = append(lines, "", titleStyle.Render(countOf(len(members), "member")))
		for _, p := range members {
			line := m.memberName(p)
			if p.Key == m.ownUser() {
				line = "You"
			}
			if p.Admin {
				line += "  " + accentStyle.Render("admin")
			}
			lines = append(lines, line)
		}
	}
	return lines
}

// memberName is a group member's display name.
func (m *Model) memberName(p whatsapp.GroupMember) string {
	return m.chatName(p.Key)
}

// savedContactName returns the contacts.json name for a number.
func (m *Model) savedContactName(key string) (string, bool) {
	for _, c := range m.contacts {
		if c.Number == key {
			return c.Name, true
		}
	}
	return "", false
}

// showMessageInfo opens the card for message i (from /act i).
func (m *Model) showMessageInfo(i int) {
	msg := m.chatMessages[i]
	m.acting, m.reacting = false, false
	m.info = &infoCard{title: "Message info", messageID: msg.WaID, lines: m.messageInfoLines(msg)}
}

func (m *Model) messageInfoLines(msg history.Message) []string {
	preview := singleLine(msg.Text)
	if msg.MediaType != "" {
		preview = singleLine(messageMediaLabel(msg))
	}
	lines := []string{truncate(preview, 60), ""}
	when := msg.Timestamp.Format("Mon 2 Jan 2006, 15:04")
	if !msg.FromMe {
		lines = append(lines, mutedStyle.Render("From  ")+m.senderName(msg), mutedStyle.Render("Received  ")+when)
		return append(lines, m.messageFlags(msg)...)
	}
	lines = append(lines, mutedStyle.Render("Sent  ")+when)
	lines = append(lines, m.messageFlags(msg)...)
	var receipts []history.Receipt
	if m.store != nil && msg.WaID != "" {
		receipts, _ = m.store.Receipts(msg.WaID)
	}
	if len(receipts) == 0 {
		return append(lines, "", mutedStyle.Render("No delivery or read receipts yet."),
			mutedStyle.Render("Receipts are recorded while the app or the daemon runs."))
	}
	groups := []struct {
		status int
		title  string
	}{{history.ReceiptPlayed, "Played"}, {history.ReceiptRead, "Read"}, {history.ReceiptDelivered, "Delivered"}}
	for _, grp := range groups {
		var rows []string
		for _, r := range receipts {
			if r.Status == grp.status {
				rows = append(rows, m.chatName(r.User)+mutedStyle.Render("  "+receiptTime(r.Time, msg.Timestamp)))
			}
		}
		if len(rows) > 0 {
			lines = append(lines, "", accentStyle.Render(grp.title))
			lines = append(lines, rows...)
		}
	}
	return lines
}

func (m *Model) messageFlags(msg history.Message) []string {
	var flags []string
	if msg.Forwarded {
		flags = append(flags, "forwarded")
	}
	if msg.Edited {
		flags = append(flags, "edited")
	}
	if msg.Starred {
		flags = append(flags, "starred")
	}
	if len(flags) == 0 {
		return nil
	}
	return []string{mutedStyle.Render("Marked  ") + strings.Join(flags, "  ·  ")}
}

// receiptTime shows the time, with the day when it differs from sent.
func receiptTime(t, sent time.Time) string {
	if t.Year() == sent.Year() && t.YearDay() == sent.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("Mon 2 Jan, 15:04")
}

// handleReceipt stores a receipt and refreshes an open message-info card.
func (m *Model) handleReceipt(ev receiptEventMsg) {
	if m.store == nil {
		return
	}
	for _, id := range ev.MessageIDs {
		_ = m.store.SaveReceipt(id, ev.User, ev.Status, ev.Time)
	}
	if m.info == nil || m.info.messageID == "" {
		return
	}
	for _, id := range ev.MessageIDs {
		if id == m.info.messageID {
			for _, msg := range m.chatMessages {
				if msg.WaID == id {
					m.info.lines = m.messageInfoLines(msg)
				}
			}
		}
	}
}

func (m Model) waitForReceipts() bubbletea.Cmd {
	if m.receiptEvents == nil {
		return nil
	}
	return func() bubbletea.Msg {
		ev, ok := <-m.receiptEvents
		if !ok {
			return nil
		}
		return receiptEventMsg(ev)
	}
}

// infoBodyRows is how many content lines fit in the card for a body budget:
// the card has a border, padding, title and footer (6 rows).
func infoBodyRows(budget int) int { return max(1, budget-6) }

func (m *Model) handleInfoKey(msg bubbletea.KeyMsg) {
	rows := infoBodyRows(m.chatLineBudget())
	last := max(0, len(m.info.lines)-rows)
	switch msg.String() {
	case "up", "k":
		m.info.scroll--
	case "down", "j":
		m.info.scroll++
	case "pgup":
		m.info.scroll -= rows
	case "pgdown", " ":
		m.info.scroll += rows
	case "home", "g":
		m.info.scroll = 0
	case "end", "G":
		m.info.scroll = last
	case "esc", "enter", "q", "i":
		m.closeInfo()
		return
	}
	m.info.scroll = max(0, min(m.info.scroll, last))
}

// renderInfoCard draws the card in exactly budget rows.
func (m Model) renderInfoCard(budget int) string {
	width := min(64, max(24, m.terminalWidth-6))
	inner := max(12, width-6)
	rows := infoBodyRows(budget)
	scroll := max(0, min(m.info.scroll, len(m.info.lines)-rows))
	end := min(len(m.info.lines), scroll+rows)
	body := make([]string, 0, rows)
	for _, line := range m.info.lines[scroll:end] {
		body = append(body, ansi.Truncate(line, inner, "…"))
	}
	title := titleStyle.Render(truncate(m.info.title, inner))
	if m.info.loading {
		title += mutedStyle.Render("  loading…")
	}
	hint := "Esc  Close"
	if len(m.info.lines) > rows {
		hint = fmt.Sprintf("↑↓  Scroll (%d–%d of %d)  •  Esc  Close", scroll+1, end, len(m.info.lines))
	}
	content := append([]string{title}, body...)
	content = append(content, mutedStyle.Render(truncate(hint, inner)))
	card := docCardStyle.Width(inner).Render(strings.Join(content, "\n"))
	placed := strings.Split(lipgloss.Place(m.terminalWidth, budget, lipgloss.Center, lipgloss.Center, card), "\n")
	if len(placed) > budget {
		placed = placed[:budget]
	}
	return strings.Join(placed, "\n")
}
