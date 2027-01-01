package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/contacts"
	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func syntheticModel(width, height, step int) *Model {
	now := time.Date(2026, 11, 29, 14, 32, 0, 0, time.Local)
	m := &Model{
		terminalWidth:  width,
		terminalHeight: height,
		windowHeight:   height,
		step:           step,
		contacts: []contacts.Contact{
			{Name: "Avery Stone", Number: "12025550101"},
			{Name: "Mina Park", Number: "12025550102"},
			{Name: "Rowan Lee", Number: "12025550103"},
		},
		conversations: []history.Conversation{
			{ChatJID: "12025550101", Text: "The draft is ready for review", Timestamp: now.Add(-4 * time.Minute)},
			{ChatJID: "12025550102", Text: "Can you check the rollout?", Timestamp: now.Add(-40 * time.Minute), FromMe: true},
			{ChatJID: "123456789@g.us", Text: "Mina: shipping note", Timestamp: now.Add(-3 * time.Hour)},
		},
		unread: map[string]int{
			"12025550101": 3,
			"12025550102": 1,
		},
		peopleNames:   map[string]string{},
		groupNames:    map[string]string{},
		archived:      map[string]bool{},
		imagePreviews: map[string]string{},
		mediaPending:  map[string]bool{},
		mediaErrors:   map[string]string{},
		activeChat:    "12025550101",
		messageLines:  []string{""},
	}
	m.filteredContacts = m.contacts
	m.chatList = m.conversations
	m.chatMessages = []history.Message{
		{ChatJID: m.activeChat, Text: "Morning — I moved the handoff to 10:30.", Timestamp: now.Add(-26 * time.Minute), WaID: "m1"},
		{ChatJID: m.activeChat, Text: "Got it. I’ll bring the rollout note.", Timestamp: now.Add(-12 * time.Minute), FromMe: true, WaID: "m2"},
		{ChatJID: m.activeChat, Text: "This is a longer line that should wrap cleanly inside the narrower workspace pane without disturbing the message columns.", Timestamp: now.Add(-6 * time.Minute), WaID: "m3", Reactions: map[string]string{"me": "👍"}},
		{ChatJID: m.activeChat, Text: "Perfect.", Timestamp: now.Add(-2 * time.Minute), FromMe: true, WaID: "m4", ReplyID: "m3", ReplyText: "This is a longer line that should wrap cleanly"},
	}
	m.chatScroll = m.maxChatScroll()
	m.scheduledList = []history.Scheduled{
		{ID: 1, ChatJID: m.activeChat, Text: "Send the summary", SendAt: now.Add(2 * time.Hour), Status: history.ScheduledPending},
		{ID: 2, ChatJID: "12025550102", Text: "Check the rollout", SendAt: now.Add(24 * time.Hour), Status: history.ScheduledPending},
	}
	return m
}

func TestSyntheticWorkspaceLayout(t *testing.T) {
	type variant struct {
		name  string
		setup func(*Model)
	}
	variants := []variant{
		{name: "base"},
		{name: "status", setup: func(m *Model) { m.statusMessage = "✅ Sent" }},
		{name: "call", setup: func(m *Model) {
			m.activeCall = &whatsapp.CallEvent{From: "12025550102", Caller: "Mina Park"}
		}},
		{name: "form", setup: func(m *Model) {
			m.form = &contactForm{kind: formEditContact, title: "Edit contact", fields: []formField{{label: "Name", value: "Avery Stone"}}}
		}},
		{name: "prompt", setup: func(m *Model) {
			m.whenPrompt, m.whenInput = true, "tomorrow 8am"
		}},
		{name: "scheduled-banner", setup: func(m *Model) {
			m.chatScheduled = []history.Scheduled{{
				ID: 3, ChatJID: m.activeChat, Text: "Send the summary",
				SendAt: time.Now().AddDate(0, 0, 1), Status: history.ScheduledPending,
			}}
		}},
		{name: "unsaved-contact", setup: func(m *Model) {
			m.activeChat = "12025550199"
			for i := range m.chatMessages {
				m.chatMessages[i].ChatJID = m.activeChat
			}
			m.chatScroll = m.maxChatScroll()
		}},
		{name: "missed", setup: func(m *Model) {
			m.scheduledList = []history.Scheduled{
				{ID: 4, ChatJID: m.activeChat, Text: "Send the summary", SendAt: time.Now().Add(-2 * time.Hour), Status: history.ScheduledMissed},
				{ID: 5, ChatJID: "12025550102", Text: "Check the rollout", SendAt: time.Now().AddDate(0, 0, 1), Status: history.ScheduledPending},
			}
			m.schedSelected = 0
			m.statusMessage = "⚠️ 1 scheduled message was missed while the app was closed — /later to send or cancel"
		}},
		{name: "select-react", setup: func(m *Model) {
			m.reacting, m.reactionTarget, m.reactionScroll = true, 2, m.chatScroll
		}},
		{name: "select-action", setup: func(m *Model) {
			m.acting, m.reactionTarget, m.reactionScroll = true, 1, m.chatScroll
		}},
		{name: "select-save", setup: func(m *Model) {
			m.savingMedia, m.saveTarget, m.saveScroll = true, 2, m.chatScroll
		}},
		{name: "select-play", setup: func(m *Model) {
			m.choosingAudio, m.audioTarget, m.audioScroll = true, 1, m.chatScroll
		}},
		{name: "document-chooser", setup: func(m *Model) {
			m.chatMessages[3] = history.Message{
				ChatJID:   m.activeChat,
				Text:      "[file] rollout-notes.pdf",
				Timestamp: m.chatMessages[3].Timestamp,
				MediaType: "document",
				MediaName: "rollout-notes.pdf",
			}
			m.chatScroll = m.maxChatScroll()
			m.openDocumentChooser(3)
		}},
	}
	for _, width := range []int{120, 80} {
		height := 36
		if width == 80 {
			height = 24
		}
		for _, step := range []int{0, 1, 3, stepScheduled} {
			for _, v := range variants {
				if v.name == "prompt" && step != stepScheduled {
					continue
				}
				if v.name == "missed" && step != stepScheduled {
					continue
				}
				if (v.name == "scheduled-banner" || v.name == "unsaved-contact") && step != 1 {
					continue
				}
				if (strings.HasPrefix(v.name, "select-") || v.name == "document-chooser") && step != 1 {
					continue
				}
				m := syntheticModel(width, height, step)
				if v.setup != nil {
					v.setup(m)
				}
				view := m.View()
				lines := strings.Split(view, "\n")
				label := fmt.Sprintf("width=%d step=%d %s", width, step, v.name)
				if len(lines) != height {
					t.Errorf("%s: got %d lines, want %d", label, len(lines), height)
				}
				for i, line := range lines {
					if w := ansi.StringWidth(line); w != width {
						t.Errorf("%s line=%d: got %d columns, want %d: %q", label, i, w, width, line)
					}
				}
			}
		}
	}
}

func TestChatBubblesStayAboveComposer(t *testing.T) {
	m := syntheticModel(120, 36, 1)
	view := m.View()
	plain := ansi.Strip(view)
	for _, want := range []string{dayLabel(m.chatMessages[0].Timestamp), "14:06", "Got it. I’ll bring the rollout note."} {
		if !strings.Contains(plain, want) {
			t.Errorf("chat view does not show %q", want)
		}
	}
	lines := strings.Split(view, "\n")
	if got := ansi.Strip(lines[len(lines)-3]); !strings.Contains(got, "Type a message") {
		t.Errorf("composer is not pinned above the footer: %q", got)
	}
}

func TestVisualTweaksStayInBudget(t *testing.T) {
	if got := lipgloss.Width(avatar("Avery Stone")); got != 4 {
		t.Errorf("avatar width = %d, want 4", got)
	}

	m := syntheticModel(120, 36, 0)
	m.searchQuery = "avery"
	m.filterContacts()
	if row := m.renderContactList(); !strings.Contains(row, matchStyle.Render("Avery")) {
		t.Errorf("contact search hit is not emphasized: %q", row)
	}

	hints := ansi.Strip(renderHints("↑↓  Navigate  •  Enter  Open chat  •  q  Quit", 78))
	if !strings.Contains(hints, "Move") || strings.Contains(hints, "Navigate") {
		t.Errorf("narrow footer hints were not compacted: %q", hints)
	}

	m = syntheticModel(120, 36, stepScheduled)
	scheduled := m.viewScheduled()
	if !strings.Contains(scheduled, schedPendingChipStyle.Render("PENDING")) {
		t.Error("pending scheduled rows have no state chip")
	}

	m = syntheticModel(120, 36, 1)
	base := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
	m.chatMessages = []history.Message{
		{ChatJID: m.activeChat, Text: "First check-in", Timestamp: base.Add(6 * time.Minute)},
		{ChatJID: m.activeChat, Text: "Second check-in", Timestamp: base.Add(7 * time.Minute)},
	}
	first, second := ansi.Strip(m.messageBlock(0, false)), ansi.Strip(m.messageBlock(1, false))
	if strings.Contains(first, "14:") {
		t.Errorf("first grouped bubble should not repeat the time: %q", first)
	}
	if !strings.Contains(second, "14:07") {
		t.Errorf("last grouped bubble should carry the time: %q", second)
	}

	m = syntheticModel(120, 36, 1)
	m.statusMessage = "✅ Sent"
	if got := m.statusLines(); got != 2 {
		t.Errorf("status band height = %d, want 2", got)
	}
	if status := ansi.Strip(m.renderStatusLine()); !strings.Contains(status, "• Sent") {
		t.Errorf("status band has no consistent dot: %q", status)
	}

	m = syntheticModel(120, 36, 0)
	m.contacts, m.filteredContacts = nil, nil
	emptyContacts := strings.Split(ansi.Strip(m.renderContactList()), "\n")
	if !strings.Contains(strings.Join(emptyContacts, "\n"), "No contacts yet") {
		t.Errorf("empty contacts state is missing: %q", emptyContacts)
	}
	if i := lineContaining(emptyContacts, "No contacts yet"); !nearMiddle(i, len(emptyContacts)) {
		t.Errorf("empty contacts state is not centered: line %d of %d", i, len(emptyContacts))
	}

	m = syntheticModel(120, 36, 3)
	m.chatList = nil
	emptyChats := strings.Split(ansi.Strip(m.renderChatsList()), "\n")
	if !strings.Contains(strings.Join(emptyChats, "\n"), "No conversations yet") {
		t.Errorf("empty chats state is missing: %q", emptyChats)
	}
	if i := lineContaining(emptyChats, "No conversations yet"); !nearMiddle(i, len(emptyChats)) {
		t.Errorf("empty chats state is not centered: line %d of %d", i, len(emptyChats))
	}

	m = syntheticModel(120, 36, 1)
	m.chatMessages = nil
	if empty := ansi.Strip(m.renderChatMessages()); !strings.Contains(empty, "No messages yet") {
		t.Errorf("empty chat state is missing: %q", empty)
	}
}

func TestVisualTweaksRound2(t *testing.T) {
	t.Run("smarter dates", func(t *testing.T) {
		if got := dayLabel(time.Date(2024, 3, 5, 10, 0, 0, 0, time.Local)); got != "Tue 5 Mar 2024" {
			t.Errorf("older date label = %q", got)
		}
		// Ten days ago, so the test also works at the start of a year.
		recent := time.Now().AddDate(0, 0, -10)
		layout := "Mon 2 Jan"
		if recent.Year() != time.Now().Year() {
			layout = "Mon 2 Jan 2006"
		}
		if got := dayLabel(recent); got != recent.Format(layout) {
			t.Errorf("recent date label = %q", got)
		}
	})

	t.Run("connection pill", func(t *testing.T) {
		m := syntheticModel(120, 36, 1)
		if pill := ansi.Strip(m.connectionPill()); !strings.Contains(pill, "offline") {
			t.Errorf("pill = %q", pill)
		}
		if header := ansi.Strip(m.renderChatHeader()); !strings.Contains(header, "offline") {
			t.Errorf("chat header has no connection state: %q", header)
		}
	})

	t.Run("bubble tails", func(t *testing.T) {
		m := syntheticModel(120, 36, 1)
		base := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
		m.chatMessages = []history.Message{
			{ChatJID: m.activeChat, Text: "First", Timestamp: base},
			{ChatJID: m.activeChat, Text: "Last", Timestamp: base.Add(time.Minute)},
		}
		first, last := ansi.Strip(m.messageBlock(0, false)), ansi.Strip(m.messageBlock(1, false))
		if strings.Contains(first, "◢") {
			t.Errorf("first bubble should not have a tail: %q", first)
		}
		if !strings.Contains(last, "◢") {
			t.Errorf("last incoming bubble has no tail: %q", last)
		}
		m.chatMessages[1].FromMe = true
		if last := ansi.Strip(m.messageBlock(1, false)); !strings.Contains(last, "◣") {
			t.Errorf("last outgoing bubble has no tail: %q", last)
		}
	})

	t.Run("reaction pills", func(t *testing.T) {
		m := syntheticModel(120, 36, 1)
		m.chatMessages[0].Reactions = map[string]string{"me": "👍", "them": "❤️"}
		block := m.messageBlock(0, false)
		plain := ansi.Strip(block)
		if !strings.Contains(plain, "👍") || !strings.Contains(plain, "❤️") {
			t.Fatalf("reaction pills are missing: %q", plain)
		}
		if !strings.Contains(block, reactionRecvPillStyle.Render("👍")) {
			t.Errorf("reaction is not rendered as a chip: %q", block)
		}
	})

	t.Run("unread divider", func(t *testing.T) {
		m := syntheticModel(120, 36, 1)
		base := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
		m.chatMessages = []history.Message{
			{ChatJID: m.activeChat, Text: "Read", Timestamp: base},
			{ChatJID: m.activeChat, Text: "Mine", Timestamp: base.Add(time.Minute), FromMe: true},
			{ChatJID: m.activeChat, Text: "Unread one", Timestamp: base.Add(2 * time.Minute)},
			{ChatJID: m.activeChat, Text: "Unread two", Timestamp: base.Add(3 * time.Minute)},
		}
		m.unread[m.activeChat] = 2
		if plain := ansi.Strip(m.messageBlock(1, false)); strings.Contains(plain, "new messages") {
			t.Errorf("divider appeared above a read message: %q", plain)
		}
		if plain := ansi.Strip(m.messageBlock(2, false)); !strings.Contains(plain, "new messages") {
			t.Errorf("divider missing above the first unread: %q", plain)
		}
		if got, want := m.messageHeight(2), strings.Count(ansi.Strip(m.messageBlock(2, false)), "\n")+1; got != want {
			t.Errorf("messageHeight ignored divider: got %d, want %d", got, want)
		}
		m.unread[m.activeChat] = 5
		if plain := ansi.Strip(m.messageBlock(0, false)); !strings.Contains(plain, "new messages") {
			t.Errorf("divider missing when badge exceeds loaded history: %q", plain)
		}
	})

	t.Run("wallpaper", func(t *testing.T) {
		m := syntheticModel(120, 36, 1)
		m.chatMessages = m.chatMessages[:1]
		m.chatScroll = m.maxChatScroll()
		lines := strings.Split(ansi.Strip(m.renderChatMessages()), "\n")
		if len(lines) < 2 || !strings.Contains(lines[0], "·") {
			t.Errorf("blank chat space has no wallpaper: %q", lines[0])
		}
	})
}

func lineContaining(lines []string, text string) int {
	for i, line := range lines {
		if strings.Contains(line, text) {
			return i
		}
	}
	return -1
}

func nearMiddle(index, total int) bool {
	return index >= total/3 && index <= (2*total)/3
}
