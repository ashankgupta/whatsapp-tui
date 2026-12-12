package tui

// Scheduling in the app. In a chat, /later with a message typed asks when
// to send it. /later otherwise opens the Scheduled screen (step 4), which
// lists every scheduled message: Enter sends now, e changes the time,
// d cancels, o opens the chat. The app sends due messages itself every few
// seconds; see scheduled.go.

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	bubbletea "github.com/charmbracelet/bubbletea"

	"whatsapp-tui/history"
	"whatsapp-tui/schedule"
)

// stepScheduled is the Scheduled screen.
const stepScheduled = 4

// TimerMarker is created in the data folder by `whatsapp-tui schedule
// install`, so the app knows messages also go out while it's closed.
const TimerMarker = "schedule-timer"

// scheduleCheckEvery is how often the open app looks for due messages.
const scheduleCheckEvery = 15 * time.Second

type (
	scheduleTickMsg   struct{}
	scheduledSentMsg  []ScheduledResult
	scheduledReadyMsg struct{} // stored data changed elsewhere; reload
)

func scheduleTick() bubbletea.Cmd {
	return bubbletea.Tick(scheduleCheckEvery, func(time.Time) bubbletea.Msg { return scheduleTickMsg{} })
}

// sendDueCmd sends whatever is due, if connected.
func (m Model) sendDueCmd() bubbletea.Cmd {
	if m.client == nil || m.store == nil {
		return nil
	}
	client, store := m.client, m.store
	return func() bubbletea.Msg {
		// Not connected yet (or offline): try again on the next tick rather
		// than use up attempts.
		if !client.IsConnected() || !client.IsLoggedIn() {
			return scheduledSentMsg(nil)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return scheduledSentMsg(SendDue(ctx, client, store, time.Now()))
	}
}

// reloadScheduled refreshes the scheduled messages shown in the open chat
// and on the Scheduled screen.
func (m *Model) reloadScheduled() {
	if m.store == nil {
		return
	}
	m.chatScheduled = nil
	if m.activeChat != "" {
		if list, err := m.store.ListScheduled(m.activeChat); err == nil {
			for _, item := range list {
				if item.Status == history.ScheduledPending || item.Status == history.ScheduledSending {
					m.chatScheduled = append(m.chatScheduled, item)
				}
			}
		}
	}
	if list, err := m.store.ListScheduled(""); err == nil {
		m.scheduledList = list
	}
	if m.schedSelected >= len(m.scheduledList) {
		m.schedSelected = max(0, len(m.scheduledList)-1)
	}
	m.adjustSchedScroll()
}

// handleScheduledSent shows what the background check sent.
func (m *Model) handleScheduledSent(results []ScheduledResult) {
	var sentTo []string
	missed := 0
	for _, r := range results {
		switch {
		case r.Missed:
			missed++
		case r.Err != nil && !r.Retry && r.Item.ID != 0:
			m.statusMessage = "❌ Scheduled message to " + m.chatName(r.Item.ChatJID) + " failed: " + r.Err.Error()
		case r.Err == nil && r.Item.ID != 0:
			sentTo = append(sentTo, m.chatName(r.Item.ChatJID))
			m.handleExternalSent(externalSentMsg{record: r.Record, to: m.chatName(r.Item.ChatJID)})
		}
	}
	if len(results) > 0 {
		m.reloadScheduled()
	}
	switch {
	case missed > 0:
		m.statusMessage = fmt.Sprintf("⚠️ %d scheduled message%s missed while the app was closed — /later to send or cancel",
			missed, plural(missed))
	case len(sentTo) == 1:
		m.statusMessage = "✅ Scheduled message sent to " + sentTo[0]
	case len(sentTo) > 1:
		m.statusMessage = fmt.Sprintf("✅ %d scheduled messages sent", len(sentTo))
	}
}

func plural(n int) string {
	if n == 1 {
		return " was"
	}
	return "s were"
}

// timerInstalled reports whether `schedule install` set up the background
// timer for this data folder.
func timerInstalled() bool {
	_, err := os.Stat(TimerMarker)
	return err == nil
}

// handleScheduleKey handles the "when?" prompt and the Scheduled screen.
// Scheduling is opened with /later from a composer or a list screen.
func (m *Model) handleScheduleKey(msg bubbletea.KeyMsg) (bubbletea.Cmd, bool) {
	// These modes consume every key themselves; a command must not open the
	// Scheduled screen or its prompt out from under them.
	if m.recorder != nil || m.choosingAudio || m.attaching || m.selecting() || m.savingMedia {
		return nil, false
	}
	if m.whenPrompt {
		return m.handleWhenKey(msg), true
	}
	if m.step == stepScheduled {
		return m.handleScheduledScreenKey(msg), true
	}
	return nil, false
}

// openScheduledScreen shows the list of scheduled messages.
func (m *Model) openScheduledScreen() {
	if m.step != stepScheduled {
		m.schedReturn = m.step
	}
	m.step = stepScheduled
	m.schedSelected, m.schedScroll = 0, 0
	m.statusMessage = ""
	m.reloadScheduled()
}

// handleWhenKey edits the "when?" prompt.
func (m *Model) handleWhenKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	switch msg.Type {
	case bubbletea.KeyEsc:
		wasBottom := m.step == 1 && m.chatScroll >= m.maxChatScroll()
		m.whenPrompt, m.whenInput, m.reschedID = false, "", 0
		m.keepChatBottom(wasBottom)
		return nil
	case bubbletea.KeyEnter:
		when, err := schedule.Parse(m.whenInput, time.Now())
		if err != nil {
			m.statusMessage = "❌ " + err.Error()
			return nil
		}
		return m.confirmWhen(when)
	case bubbletea.KeyBackspace:
		if r := []rune(m.whenInput); len(r) > 0 {
			m.whenInput = string(r[:len(r)-1])
		}
	case bubbletea.KeyCtrlU:
		m.whenInput = ""
	case bubbletea.KeySpace:
		m.whenInput += " "
	case bubbletea.KeyRunes:
		m.whenInput += typedText(msg.Runes)
	}
	return nil
}

// confirmWhen schedules the typed message, or moves a scheduled one.
func (m *Model) confirmWhen(when time.Time) bubbletea.Cmd {
	if m.store == nil {
		m.statusMessage = "❌ Chat history isn't available"
		return nil
	}
	label := schedule.Describe(when, time.Now())

	if m.reschedID != 0 {
		ok, err := m.store.RescheduleScheduled(m.reschedID, when)
		m.whenPrompt, m.whenInput, m.reschedID = false, "", 0
		switch {
		case err != nil:
			m.statusMessage = "❌ Could not change the time: " + err.Error()
		case !ok:
			m.statusMessage = "That message was already sent or cancelled"
		default:
			m.statusMessage = "🕒 Moved to " + label
		}
		m.reloadScheduled()
		return nil
	}

	text := strings.TrimSpace(strings.Join(m.messageLines, "\n"))
	wasBottom := m.chatScroll >= m.maxChatScroll()
	if _, err := m.store.AddScheduled(history.Scheduled{ChatJID: m.activeChat, Text: text, SendAt: when}); err != nil {
		m.statusMessage = "❌ Could not schedule: " + err.Error()
		return nil
	}
	m.whenPrompt, m.whenInput = false, ""
	m.messageLines, m.currentLine, m.cursorPos = []string{""}, 0, 0
	m.replyTo = nil
	m.reloadScheduled()
	m.keepChatBottom(wasBottom)
	m.statusMessage = "🕒 Scheduled for " + label
	if !timerInstalled() {
		m.statusMessage += " · keep the app open, or run 'whatsapp-tui schedule install' to send while it's closed"
	}
	return nil
}

// handleScheduledScreenKey handles keys on the Scheduled screen.
func (m *Model) handleScheduledScreenKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	list := m.scheduledList
	var item *history.Scheduled
	if m.schedSelected < len(list) {
		item = &list[m.schedSelected]
	}
	switch msg.String() {
	case "esc", "q":
		m.step = m.schedReturn
		if m.step == stepScheduled {
			m.step = 0
		}
		m.statusMessage = ""
		if m.step == 1 {
			m.reloadScheduled()
			m.chatScroll = m.maxChatScroll()
		}
	case "up", "k":
		if m.schedSelected > 0 {
			m.schedSelected--
		}
		m.adjustSchedScroll()
	case "down", "j":
		if m.schedSelected < len(list)-1 {
			m.schedSelected++
		}
		m.adjustSchedScroll()
	case "/":
		m.statusMessage = "Commands: " + commandSummary()
	case "enter":
		if item == nil {
			return nil
		}
		if item.Status == history.ScheduledSending {
			m.statusMessage = "Already being sent"
			return nil
		}
		if _, err := m.store.RescheduleScheduled(item.ID, time.Now()); err != nil {
			m.statusMessage = "❌ " + err.Error()
			return nil
		}
		m.statusMessage = "Sending to " + m.chatName(item.ChatJID) + "..."
		m.reloadScheduled()
		return m.sendDueCmd()
	case "e":
		if item == nil || item.Status == history.ScheduledSending {
			return nil
		}
		m.whenPrompt, m.whenInput, m.reschedID = true, "", item.ID
		m.statusMessage = ""
	case "d", "x", "delete":
		if item == nil {
			return nil
		}
		ok, err := ForgetScheduled(m.store, item.ID)
		switch {
		case err != nil:
			m.statusMessage = "❌ " + err.Error()
		case !ok:
			m.statusMessage = "Too late: it's being sent"
		default:
			m.statusMessage = "Cancelled the message to " + m.chatName(item.ChatJID)
		}
		m.reloadScheduled()
	case "o":
		if item == nil {
			return nil
		}
		return m.openChat(item.ChatJID)
	}
	return nil
}

// schedRows is how many two-line records fit on the Scheduled screen.
func (m Model) schedRows() int {
	// Header, spacer, section label, spacer below it and footer.
	chrome := 5 + m.callBannerLines() + m.statusLines()
	if !timerInstalled() && len(m.scheduledList) > 0 {
		chrome += 2 // blank line plus the timer hint
	}
	if m.whenPrompt {
		chrome += 2 // blank line plus the time prompt
	}
	rows := (m.terminalHeight - 1 - chrome) / 2
	return max(1, rows)
}

func (m *Model) adjustSchedScroll() {
	rows := m.schedRows()
	if m.schedSelected < m.schedScroll {
		m.schedScroll = m.schedSelected
	}
	if m.schedSelected >= m.schedScroll+rows {
		m.schedScroll = m.schedSelected - rows + 1
	}
	if m.schedScroll < 0 {
		m.schedScroll = 0
	}
}

// scheduledTimeCell renders the row's time column with a compact state chip
// for the states a user needs to notice at a glance.
func scheduledTimeCell(item history.Scheduled, now time.Time, selected bool) string {
	when := schedule.Describe(item.SendAt, now)
	detailStyle := mutedStyle
	if selected {
		detailStyle = secondaryStyle
	}
	switch item.Status {
	case history.ScheduledPending:
		return schedPendingChipStyle.Render("PENDING") + " " + detailStyle.Render(when)
	case history.ScheduledMissed:
		return schedMissedChipStyle.Render("MISSED") + " " + detailStyle.Render(when)
	case history.ScheduledFailed:
		detail := singleLine(item.Error)
		if detail == "" {
			detail = "error"
		}
		return schedFailedChipStyle.Render("FAILED") + " " + detailStyle.Render(truncate(detail, 20))
	case history.ScheduledSending:
		return schedSendingChipStyle.Render("SENDING")
	default:
		return detailStyle.Render(when)
	}
}

// viewScheduled draws the Scheduled screen.
func (m Model) viewScheduled() string {
	header := m.renderHeader(
		brandStyle.Render("◆ WhatsApp")+mutedStyle.Render("  /  ")+titleStyle.Render("Scheduled"),
		m.connectionPill()+"  "+keyStyle.Render("Esc")+mutedStyle.Render(" back"),
	)
	footer := "↑↓  Navigate  •  Enter  Send now  •  /  Commands  •  e  Change time  •  d  Cancel  •  o  Open chat  •  Esc  Back"
	if m.whenPrompt {
		footer = "Enter  Set time  •  ^U  Clear  •  Esc  Cancel"
	}
	now := time.Now()
	start := m.schedScroll
	end := min(len(m.scheduledList), start+m.schedRows())

	var rows []string
	for i := start; i < end; i++ {
		item := m.scheduledList[i]
		whenCell := scheduledTimeCell(item, now, i == m.schedSelected)
		name := m.chatName(item.ChatJID)
		rows = append(rows, m.renderListRowStyledTime(listTagAvatar("at", name), name, whenCell,
			ScheduledSummary(item), 0, i == m.schedSelected))
	}
	if len(rows) == 0 {
		rows = append(rows, m.renderNote("   Nothing scheduled. In a chat, type a message and run /later with the time."))
	}

	sections := []string{"", m.renderSectionLabel("SCHEDULED", fmt.Sprintf("%d", len(m.scheduledList))), "", strings.Join(rows, "\n")}
	if !timerInstalled() && len(m.scheduledList) > 0 {
		sections = append(sections, "", m.renderNote("   Messages go out while the app is open; run whatsapp-tui schedule install to send while closed"))
	}
	if m.whenPrompt {
		// The prompt sits just above the footer, with a spacer of its own.
		sections = append(sections, "", m.renderWhenPrompt())
	}
	return m.viewSections(header, m.renderFooter(footer), sections...)
}

// renderWhenPrompt is the one-line "Send at:" input with a live preview.
func (m Model) renderWhenPrompt() string {
	label := "at: "
	if m.reschedID != 0 {
		label = "new time: "
	}
	preview := mutedStyle.Render("e.g. " + schedule.Examples)
	if strings.TrimSpace(m.whenInput) != "" {
		if when, err := schedule.Parse(m.whenInput, time.Now()); err == nil {
			preview = successTextStyle.Render("→ " + schedule.Describe(when, time.Now()))
		} else {
			preview = mutedStyle.Render("…")
		}
	}
	line := accentBoldStyle.Render(label) + normalStyle.Render(m.whenInput) + accentStyle.Render("▏") + "  " + preview +
		mutedStyle.Render("  ·  Enter set · Esc cancel")
	innerWidth := m.terminalWidth - 4
	if innerWidth < 10 {
		innerWidth = 10
	}
	return inputBarStyle.Width(innerWidth).Render(line)
}

// renderScheduledBanner is the line above the input in a chat: the "when?"
// prompt, or a note about the chat's scheduled messages.
func (m Model) renderScheduledBanner() string {
	if m.whenPrompt {
		return m.renderWhenPrompt()
	}
	if len(m.chatScheduled) == 0 {
		return ""
	}
	next := m.chatScheduled[0]
	text := "at " + ScheduledSummary(next)
	label := fmt.Sprintf("%d scheduled · next %s", len(m.chatScheduled), schedule.Describe(next.SendAt, time.Now()))
	if len(m.chatScheduled) == 1 {
		label = "scheduled for " + schedule.Describe(next.SendAt, time.Now())
	}
	width := m.terminalWidth - 2
	if width < 10 {
		width = 10
	}
	head := accentStyle.Render(truncate(text, max(4, width/3)))
	line := " " + head + mutedStyle.Render("  "+label+"  ·  /later see all")
	return truncate(line, width+1)
}

// ScheduledChanged tells the open app that scheduled messages changed
// elsewhere (the command line), for Program.Send.
func ScheduledChanged() bubbletea.Msg { return scheduledReadyMsg{} }

// checkScheduledMsg asks for a check outside the regular ticks.
type checkScheduledMsg struct{}

// CheckScheduled asks the open app to send due scheduled messages now.
func CheckScheduled() bubbletea.Msg { return checkScheduledMsg{} }
