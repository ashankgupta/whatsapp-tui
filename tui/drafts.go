package tui

import (
	"strings"

	"whatsapp-tui/history"
)

// Unsent text is kept per chat. It is stored in history.db when the chat is
// left or the app quits, and put back in the composer when the chat opens.

// composing reports whether the composer holds text for the active chat. The
// Scheduled screen opened from a chat keeps that chat's text underneath.
func (m Model) composing() bool {
	return m.activeChat != "" && (m.step == 1 || m.step == stepScheduled && m.schedReturn == 1)
}

// stashDraft keeps what is typed in the open chat. While a sent message is
// being edited the composer holds that message, so the draft is left alone.
func (m *Model) stashDraft() {
	if !m.composing() || m.editing != nil {
		return
	}
	d := history.Draft{Text: strings.Join(m.messageLines, "\n")}
	if strings.TrimSpace(d.Text) == "" {
		d.Text = ""
	}
	for label, jid := range m.draftMentions {
		if strings.Contains(d.Text, label) {
			if d.Mentions == nil {
				d.Mentions = map[string]string{}
			}
			d.Mentions[label] = jid
		}
	}
	m.setDraft(m.activeChat, d)
}

// setDraft replaces a chat's draft; an empty text removes it.
func (m *Model) setDraft(chatJID string, d history.Draft) {
	if _, had := m.drafts[chatJID]; !had && d.Text == "" {
		return
	}
	if d.Text == "" {
		delete(m.drafts, chatJID)
	} else {
		if m.drafts == nil {
			m.drafts = map[string]history.Draft{}
		}
		m.drafts[chatJID] = d
	}
	if m.store == nil {
		return
	}
	if err := m.store.SaveDraft(chatJID, d); err != nil {
		m.statusMessage = "Could not save draft: " + err.Error()
	}
}

// restoreDraft puts the active chat's draft in the composer.
func (m *Model) restoreDraft() {
	d := m.drafts[m.activeChat]
	m.messageLines = strings.Split(d.Text, "\n")
	m.currentLine = len(m.messageLines) - 1
	m.draftMentions = nil
	for label, jid := range d.Mentions {
		if m.draftMentions == nil {
			m.draftMentions = map[string]string{}
		}
		m.draftMentions[label] = jid
	}
}

// draftPreview is the chat list preview of a draft, or "" without one.
func (m Model) draftPreview(chatJID string) string {
	d, ok := m.drafts[chatJID]
	if !ok {
		return ""
	}
	return "Draft: " + strings.Join(strings.Fields(d.Text), " ")
}

// SaveOpenDraft keeps the text of the open chat when the program ends.
func (m *Model) SaveOpenDraft() { m.stashDraft() }

// loadDrafts reads the saved drafts at startup.
func loadDrafts(store *history.Store) map[string]history.Draft {
	if store != nil {
		if drafts, err := store.Drafts(); err == nil {
			return drafts
		}
	}
	return map[string]history.Draft{}
}
