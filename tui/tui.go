package tui

import (
	"fmt"
	"strings"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
)

func (m Model) Init() bubbletea.Cmd {
	return bubbletea.Batch(m.waitForIncoming(), m.waitForCall(), m.waitForArchive(),
		m.waitForRead(), m.waitForNames(), m.waitForSettings(), m.waitForReceipts(),
		m.loadPeopleNamesCmd(), m.fetchGroupNamesCmd(),
		bubbletea.Tick(3*time.Second, func(time.Time) bubbletea.Msg { return scheduleTickMsg{} }))
}

func (m Model) View() string {
	if m.help != nil {
		// Images are not placed under the card: Sixel pixels would cover it.
		return m.overlayHelp(m.screenView())
	}
	if m.step == 1 {
		return m.placeSixels(m.viewChat())
	}
	return m.screenView()
}

func (m Model) screenView() string {
	switch m.step {
	case 0:
		return m.viewContacts()
	case 1:
		return m.viewChat()
	case 3:
		return m.viewChats()
	case stepScheduled:
		return m.viewScheduled()
	}
	return ""
}

// viewSections stacks header, optional call banner and body, then pins the
// footer to the last terminal line. Every section fills the terminal width.
func (m Model) viewSections(header, footer string, sections ...string) string {
	parts := []string{header}
	headerLines := strings.Count(header, "\n") + 1
	if m.activeCall != nil {
		parts = append(parts, m.renderCallBanner(), withBackground(strings.Repeat(" ", max(1, m.terminalWidth)), colorOnAccent, m.terminalWidth))
		headerLines += 2
	}
	parts = append(parts, sections...)
	lines := strings.Split(strings.Join(parts, "\n"), "\n")

	// The contact dialog sits just above the footer; the chat view places it
	// in the input area itself.
	if m.form != nil && m.step != 1 {
		form := strings.Split(m.renderForm(), "\n")
		if height := m.terminalHeight - 1 - m.statusLines() - len(form); height > 0 {
			if len(lines) > height {
				lines = lines[:height]
			}
			for len(lines) < height {
				lines = append(lines, "")
			}
		}
		lines = append(lines, form...)
	}

	if height := m.terminalHeight - 1 - m.statusLines(); height > 0 {
		if len(lines) > height {
			lines = lines[:height]
		}
		for len(lines) < height {
			lines = append(lines, "")
		}
	}
	bodyStart := min(headerLines, len(lines))
	lines = append(lines[:bodyStart:bodyStart], m.frameBody(lines[bodyStart:])...)
	if status := m.renderStatusLine(); status != "" {
		lines = append(lines, status)
	}
	return strings.Join(append(lines, footer), "\n")
}

func (m Model) viewContacts() string {
	header := m.renderHeader(
		brandStyle.Render("◆ WhatsApp"),
		m.connectionPill(),
	)
	count := fmt.Sprintf("%d", len(m.filteredContacts))
	if len(m.filteredContacts) != len(m.contacts) {
		count = fmt.Sprintf("%d of %d", len(m.filteredContacts), len(m.contacts))
	}

	return m.viewSections(
		header,
		m.renderFooter("↑↓  Navigate  •  Enter  Open chat  •  /new  New contact  •  /name  Edit  •  /delete  Delete  •  Tab  Recent  •  /open  WhatsApp  •  /help  Commands  •  q  Quit"),
		"",
		m.renderSearch(),
		"",
		m.renderSectionLabel("CONTACTS", count),
		m.renderContactList(),
	)
}

func (m Model) viewChat() string {
	hints := "Enter  Send  ·  /help  Commands  ·  ^E  Emoji  ·  Tab  Recents  ·  ^N  New line  ·  Esc  Back"
	if m.savingMedia {
		hints = "↑↓  Select  •  Enter  Save to downloads/  •  Esc  Cancel"
	} else if m.reacting {
		hints = "↑↓  Select message  •  1-6  React  •  +  More emoji  •  Esc  Cancel"
	} else if m.acting {
		hints = "↑↓  Select message  •  r  Reply  •  f  Forward  •  c  Copy  •  s  Star  •  i  Info  •  e  Edit  •  d  Delete  •  Esc  Cancel"
		if m.confirmDelete {
			hints = "y  Delete for everyone  •  any other key  Cancel"
		}
	} else if m.editing != nil {
		hints = "Enter  Save edit  •  Esc  Cancel edit"
	} else if m.replyTo != nil {
		hints = "Enter  Send reply  •  Esc  Cancel reply  •  /act  Message actions"
	}
	if m.attaching {
		hints = "↑↓  Select  •  Enter  Open / Send  •  Tab  Mark  •  ←  Up  •  Type  Filter  •  Esc  Cancel"
	}
	switch {
	case m.whenPrompt:
		hints = "Enter  Schedule  •  ^U  Clear  •  Esc  Cancel"
	case m.recorder != nil:
		hints = "Enter  Send voice message  •  Esc  Discard"
	case m.choosingAudio:
		hints = "↑↓  Select voice message or video  •  Enter  Play  •  Esc  Cancel"
	}
	if len(m.pendingFiles) > 0 {
		hints = "Type  Caption  •  Enter  Send  •  Esc  Cancel"
	}
	if len(m.slashCandidates()) > 0 {
		hints = "↑↓  Choose command  •  Enter  Run  •  Tab  Complete  •  Esc  Hide  •  F1  All commands"
	}
	if len(m.mentionCandidates()) > 0 {
		hints = "↑↓  Choose  •  Tab / Enter  Mention  •  Esc  Hide list"
	}
	if m.info != nil {
		hints = "↑↓  Scroll  •  Esc  Close"
	}
	if m.gallery != nil {
		hints = "←↑↓→  Move  •  Tab  Media / Docs / Audio  •  Enter  Open  •  d  Download  •  g  Show in chat  •  Esc  Close"
	}
	if m.forward != nil {
		hints = "↑↓  Select  •  Space  Mark (up to 5)  •  Enter  Forward  •  Type  Search  •  Esc  Cancel"
	}
	if m.finding {
		hints = "↑↓  Older / newer match  •  Enter  Stay here  •  Esc  Back"
	}
	if m.emojiPick != nil {
		verb := "Insert"
		if m.emojiPick.reaction {
			verb = "React"
		}
		hints = "←↑↓→  Move  •  Enter  " + verb + "  •  Tab  Category  •  Type  Search  •  Esc  Close"
	}
	if m.docChoice != nil {
		hints = "↑↓  Choose  •  Enter  Confirm  •  d  Download  •  o  Open  •  Esc  Cancel"
	}
	input := m.renderInput()
	if m.form != nil {
		input = m.renderForm()
	}
	sections := []string{"", m.renderChatMessages(), ""}
	var banner string
	switch {
	case m.whenPrompt:
		banner = m.renderWhenPrompt()
	default:
		banner = m.renderComposerBanner()
		if banner == "" {
			banner = m.renderScheduledBanner()
		}
	}
	if banner != "" {
		if m.selecting() {
			sections = append(sections, "")
		} else {
			sections = append(sections, banner)
		}
	}
	return m.viewSections(m.renderChatHeader(), m.renderFooter(hints), append(sections, input)...)
}

func (m Model) viewChats() string {
	title, label := "Recent chats", "CHATS"
	count := fmt.Sprintf("%d", len(m.chatList))
	footer := "↑↓  Navigate  •  Enter  Open  •  s  Save contact  •  a  Archive  •  p  Pin  •  m  Mute  •  v  Archived  •  Tab  Contacts  •  /open  WhatsApp  •  q  Quit"
	footer = "/  Search or command  •  " + footer
	switch {
	case m.chatSearching:
		footer = "Type or /command  •  ↑↓  Navigate  •  Enter  Open  •  ^U  Clear  •  Esc  Close search"
		label, count = "RESULTS", fmt.Sprintf("%d", len(m.chatList))
	case m.chatSearch != "":
		label, count = "RESULTS", fmt.Sprintf("%d", len(m.chatList))
	case m.showArchived:
		title, label = "Archived", "ARCHIVED"
		footer = "/  Search  •  ↑↓  Navigate  •  Enter  Open  •  a  Unarchive  •  v  Back to chats  •  Esc  Back  •  q  Quit"
	case m.archivedCount > 0:
		count = fmt.Sprintf("%d  ·  %d archived", len(m.chatList), m.archivedCount)
	}

	header := m.renderHeader(
		brandStyle.Render("◆ WhatsApp")+mutedStyle.Render("  /  ")+titleStyle.Render(title),
		m.connectionPill()+"  "+keyStyle.Render("Tab")+mutedStyle.Render(" contacts"),
	)
	return m.viewSections(
		header,
		m.renderFooter(footer),
		"",
		m.renderChatSearch(),
		"",
		m.renderSectionLabel(label, count),
		m.renderChatsList(),
	)
}

// senderName resolves the display name for the sender of a message.
func (m Model) senderName(msg history.Message) string {
	if msg.FromMe {
		return "You"
	}
	if strings.Contains(msg.ChatJID, "@") && msg.SenderJID != "" {
		return m.chatName(msg.SenderJID)
	}
	return m.chatName(msg.ChatJID)
}
