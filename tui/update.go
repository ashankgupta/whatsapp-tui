package tui

import (
	"github.com/rivo/uniseg"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// clearStatusMsg hides a notification once it has been shown long enough.
type clearStatusMsg struct{ seq int }

// Update handles a message, then keeps the layout steady when the
// notification line appears or disappears and hides finished notifications
// after a few seconds.
func (m *Model) Update(msg bubbletea.Msg) (bubbletea.Model, bubbletea.Cmd) {
	if clear, ok := msg.(clearStatusMsg); ok {
		if clear.seq != m.statusSeq || m.statusBusy() {
			return m, nil
		}
		before := m.statusLines()
		wasBottom := m.step == 1 && !m.selecting() && m.chatScroll >= m.maxChatScroll()
		m.statusMessage = ""
		m.afterStatusResize(before, wasBottom)
		return m, nil
	}

	status, before := m.statusMessage, m.statusLines()
	wasBottom := m.step == 1 && !m.selecting() && m.chatScroll >= m.maxChatScroll()
	model, cmd := m.update(msg)
	m.afterStatusResize(before, wasBottom)

	if m.statusMessage != status {
		m.statusSeq++
		if m.statusMessage != "" && !m.statusBusy() {
			seq, wait := m.statusSeq, 4*time.Second
			if strings.HasPrefix(m.statusMessage, "❌") || strings.HasPrefix(m.statusMessage, "⚠️") {
				wait = 8 * time.Second
			}
			cmd = bubbletea.Batch(cmd, bubbletea.Tick(wait, func(time.Time) bubbletea.Msg { return clearStatusMsg{seq: seq} }))
		}
	}
	return model, cmd
}

// statusBusy reports whether the notification describes work still in
// progress, which stays until the work finishes.
func (m Model) statusBusy() bool {
	return m.isSending || m.isUploading || m.isSavingMedia || m.isArchiving ||
		m.openingFile || m.player != nil || m.playingID != "" || m.finding || m.isSyncing
}

// afterStatusResize keeps lists and the chat in place when the notification
// line takes or gives back a row.
func (m *Model) afterStatusResize(before int, wasBottom bool) {
	if m.statusLines() == before {
		return
	}
	switch m.step {
	case 0:
		m.adjustScroll()
	case 1:
		m.keepChatBottom(wasBottom)
	case 3:
		m.adjustConvScroll()
	case stepScheduled:
		m.adjustSchedScroll()
	}
}

func (m *Model) update(msg bubbletea.Msg) (bubbletea.Model, bubbletea.Cmd) {
	switch msg := msg.(type) {
	case bubbletea.WindowSizeMsg:
		m.terminalWidth = msg.Width
		m.terminalHeight = msg.Height
		if graphics.mode == graphicsSixel {
			oldW, oldH := graphics.cellW, graphics.cellH
			if refreshCellSize() && (oldW != graphics.cellW || oldH != graphics.cellH) {
				clear(m.sixels)
			}
		}
		m.windowHeight = msg.Height - 10
		if m.windowHeight < 3 {
			m.windowHeight = 3
		}
		if m.step == 0 {
			m.adjustScroll()
		} else if m.step == 1 {
			m.chatScroll = m.maxChatScroll()
		} else if m.step == 3 {
			m.adjustConvScroll()
		}
		return m, nil

	case bubbletea.MouseMsg:
		if m.step == 1 && m.emojiPick != nil {
			return m, m.handleEmojiMouse(msg)
		}
		if m.step == 1 && m.gallery != nil {
			return m, m.handleGalleryMouse(msg)
		}
		if msg.Button != bubbletea.MouseButtonLeft || msg.Action != bubbletea.MouseActionPress {
			return m, nil
		}
		if m.docChoice != nil {
			return m, m.handleDocumentChooserClick(msg)
		}
		if m.form != nil || m.activeCall != nil || m.selectionActive() ||
			m.attaching || m.whenPrompt || m.recorder != nil || m.choosingAudio {
			return m, nil
		}
		if index := m.documentIndexAtMouse(msg); index >= 0 {
			m.openDocumentChooser(index)
		}
		return m, nil

	case bubbletea.KeyMsg:
		if msg.Type == bubbletea.KeyCtrlC {
			m.stopAudio()
			return m, bubbletea.Quit
		}

		if m.help != nil {
			return m, m.handleHelpKey(msg)
		}
		if msg.Type == bubbletea.KeyF1 && m.form == nil {
			m.openHelp()
			return m, nil
		}

		if m.activeCall != nil {
			switch msg.String() {
			case "ctrl+d":
				wasBottom := m.step == 1 && !m.selecting() && m.chatScroll >= m.maxChatScroll()
				call := *m.activeCall
				m.activeCall = nil
				m.statusMessage = "Rejecting call..."
				m.keepChatBottom(wasBottom)
				return m, m.rejectCallCmd(call)
			case "esc":
				wasBottom := m.step == 1 && !m.selecting() && m.chatScroll >= m.maxChatScroll()
				m.activeCall = nil
				m.statusMessage = "Call alert hidden"
				m.keepChatBottom(wasBottom)
				return m, nil
			}
		}

		if m.form != nil {
			return m, m.handleFormKey(msg)
		}

		if cmd, handled := m.handleScheduleKey(msg); handled {
			return m, cmd
		}

		if cmd, handled := m.handleVoiceKey(msg); handled {
			return m, cmd
		}

		if m.step == 1 && m.docChoice != nil {
			cmd, _ := m.handleDocumentChoiceKey(msg)
			return m, cmd
		}

		if m.step == 3 {
			if cmd, handled := m.handleChatSearchKey(msg); handled {
				return m, cmd
			}
		}

		if m.step == 1 && !m.attaching && m.savingMedia {
			switch msg.String() {
			case "enter":
				if cmd := m.saveSelectedMedia(); cmd != nil {
					return m, cmd
				}
				return m, nil
			case "up", "k":
				if m.saveTarget > 0 {
					m.saveTarget--
				}
			case "down", "j":
				if m.saveTarget < len(m.chatMessages)-1 {
					m.saveTarget++
				}
			case "esc":
				m.savingMedia = false
				m.chatScroll = m.saveScroll
				m.statusMessage = ""
			}
			return m, nil
		}

		if m.step == 1 && m.emojiPick != nil {
			return m, m.handleEmojiKey(msg)
		}

		if m.step == 1 && m.gallery != nil {
			return m, m.handleGalleryKey(msg)
		}

		if m.step == 1 && m.forward != nil {
			return m, m.handleForwardKey(msg)
		}

		if m.step == 1 && m.info != nil {
			m.handleInfoKey(msg)
			return m, nil
		}

		if m.step == 1 && m.finding {
			return m, m.handleFindKey(msg)
		}

		if m.step == 1 && m.reacting {
			switch msg.String() {
			case "1", "2", "3", "4", "5", "6":
				if m.reactionTarget < 0 || m.reactionTarget >= len(m.chatMessages) {
					m.reacting = false
					m.statusMessage = "No message to react to"
					return m, nil
				}
				return m, m.reactWith(reactionEmojis[int(msg.Runes[0]-'1')])
			case "+", "=":
				m.openEmojiPicker(true)
			case "up", "k":
				if m.reactionTarget > 0 {
					m.reactionTarget--
				}
			case "down", "j":
				if m.reactionTarget < len(m.chatMessages)-1 {
					m.reactionTarget++
				}
			case "esc":
				m.reacting = false
				m.chatScroll = m.reactionScroll
				m.statusMessage = ""
			}
			return m, nil
		}

		if m.step == 1 && m.acting {
			return m, m.handleActionKey(msg)
		}

		if m.step == 1 && m.attaching && m.filePick != nil {
			return m, m.handlePickerKey(msg)
		}

		if m.step == 1 && m.handleMentionKey(msg) {
			return m, nil
		}

		if m.step == 1 && m.handleSlashKey(msg) {
			return m, nil
		}
		if m.step == 1 && msg.Type == bubbletea.KeyEnter && len(m.pendingFiles) == 0 {
			if cmd, ok := m.slashEnter(); ok {
				return m, cmd
			}
		}

		if m.step == 1 && len(m.pendingFiles) > 0 {
			switch msg.Type {
			case bubbletea.KeyEnter:
				// A command typed in the caption box still runs (e.g. /help);
				// anything else is the caption.
				if strings.HasPrefix(m.commandText(), "/") && !strings.HasPrefix(m.commandText(), "//") {
					if cmd, handled := m.runCommand(m.commandText()); handled {
						return m, cmd
					}
				}
				return m, m.sendPendingFiles()
			case bubbletea.KeyEsc:
				m.cancelPendingFiles()
				return m, nil
			}
		}

		if msg.String() == "q" && m.step != 1 && !(m.step == 0 && m.searchQuery != "") {
			m.stopAudio()
			return m, bubbletea.Quit
		}

		switch msg.Type {
		case bubbletea.KeyCtrlE:
			if m.step == 1 {
				m.openEmojiPicker(false)
				return m, nil
			}

		case bubbletea.KeyCtrlX:
			if m.step == 1 {
				return m, m.commandEditor(m.commandText())
			}

		case bubbletea.KeyCtrlN:
			if m.step == 1 {
				wasBottom := m.chatScroll >= m.maxChatScroll()
				m.messageLines = append(m.messageLines, "")
				m.currentLine = len(m.messageLines) - 1
				if wasBottom {
					m.chatScroll = m.maxChatScroll()
				}
				return m, nil
			}

		case bubbletea.KeyEnter:
			if cmd, handled := m.runCommand(m.commandText()); handled {
				return m, cmd
			}
			switch m.step {
			case 0:
				if m.addContactSelected() {
					m.openNewContactForm()
					return m, nil
				}
				return m, m.openChat(m.filteredContacts[m.selected].Number)
			case 1:
				if m.isSending || m.isUploading {
					m.statusMessage = "Please wait for the current send to finish"
					return m, nil
				}
				text := strings.TrimSpace(unescapeCommand(strings.Join(m.messageLines, "\n")))
				if text == "" {
					m.statusMessage = "Message cannot be empty"
					return m, nil
				}
				m.isSending = true
				if m.editing != nil {
					m.statusMessage = "Saving edit..."
					return m, m.editMessageCmd(*m.editing, text)
				}
				m.statusMessage = "Sending message..."
				cmd := m.sendMessageCmd()
				m.draftMentions, m.mention = nil, mentionState{}
				return m, cmd
			case 3:
				if len(m.chatList) > 0 && m.convSelected < len(m.chatList) {
					return m, m.openChat(m.chatList[m.convSelected].ChatJID)
				}
			}

		case bubbletea.KeyTab:
			if m.step == 0 {
				m.showArchived = false
				m.refreshConversations()
				m.step = 3
				m.convSelected = 0
				m.convScroll = 0
				m.statusMessage = ""
			} else if m.step == 3 {
				m.stopChatSearch()
				m.step = 0
			}

		case bubbletea.KeyUp:
			switch m.step {
			case 0:
				if m.selected > 0 {
					m.selected--
					m.adjustScroll()
				} else {
					m.addRowSelected = true
				}
			case 1:
				if m.chatScroll > 0 {
					m.chatScroll--
				}
			case 3:
				if m.convSelected > 0 {
					m.convSelected--
					m.adjustConvScroll()
				}
			}

		case bubbletea.KeyDown:
			switch m.step {
			case 0:
				if m.addRowSelected {
					m.addRowSelected = false
				} else if m.selected < len(m.filteredContacts)-1 {
					m.selected++
					m.adjustScroll()
				}
			case 1:
				if m.chatScroll < m.maxChatScroll() {
					m.chatScroll++
				}
			case 3:
				if m.convSelected < len(m.chatList)-1 {
					m.convSelected++
					m.adjustConvScroll()
				}
			}

		case bubbletea.KeyEsc:
			switch m.step {
			case 0:
				m.searchQuery = ""
				m.filterContacts()
				m.selected = 0
				m.scrollOffset = 0
			case 1:
				if m.replyTo != nil || m.editing != nil {
					m.cancelComposer()
					return m, nil
				}
				m.step = m.returnStep
				m.statusMessage = ""
				if m.step == 3 {
					m.refreshConversations()
				}
			case 3:
				if m.chatSearch != "" {
					m.stopChatSearch()
				} else if m.showArchived {
					m.setShowArchived(false)
				} else {
					m.step = 0
				}
			}

		case bubbletea.KeyBackspace:
			if m.step == 0 && len(m.searchQuery) > 0 {
				m.searchQuery = m.searchQuery[:len(m.searchQuery)-1]
				m.filterContacts()
				m.adjustSelection()
			} else if m.step == 1 {
				wasBottom := m.chatScroll >= m.maxChatScroll()
				before := len(m.messageLines)
				m.deleteInputRune()
				if wasBottom && len(m.messageLines) < before {
					m.chatScroll = m.maxChatScroll()
				}
			}

		case bubbletea.KeySpace:
			if m.step == 0 {
				m.searchQuery += " "
				m.filterContacts()
				m.adjustSelection()
			} else if m.step == 1 {
				m.appendInput(" ")
			}

		case bubbletea.KeyRunes:
			if m.step == 0 {
				m.searchQuery += typedText(msg.Runes)
				m.filterContacts()
				m.adjustSelection()
			} else if m.step == 1 {
				m.appendInput(typedText(msg.Runes))
			} else if m.step == 3 {
				switch string(msg.Runes) {
				case "a":
					if m.isArchiving || len(m.chatList) == 0 || m.convSelected >= len(m.chatList) {
						return m, nil
					}
					chat := m.chatList[m.convSelected]
					m.isArchiving = true
					if m.showArchived {
						m.statusMessage = "Unarchiving " + m.chatName(chat.ChatJID) + "..."
					} else {
						m.statusMessage = "Archiving " + m.chatName(chat.ChatJID) + "..."
					}
					return m, m.archiveChatCmd(chat, !m.showArchived)
				case "v":
					m.setShowArchived(!m.showArchived)
					m.statusMessage = ""
				case "p", "m":
					if len(m.chatList) == 0 || m.convSelected >= len(m.chatList) {
						return m, nil
					}
					chat := m.chatList[m.convSelected].ChatJID
					if string(msg.Runes) == "p" {
						return m, m.pinCmd(chat, !m.isPinned(chat))
					}
					muted := m.isMuted(chat)
					return m, m.muteCmd(chat, !muted, defaultMute, "for 8 hours")
				case "s":
					if len(m.chatList) > 0 && m.convSelected < len(m.chatList) {
						m.openEditContactForm(m.chatList[m.convSelected].ChatJID)
					}
				case "/":
					m.chatSearching = true
					m.statusMessage = ""
				}
			}
		}

	case nameUpdateMsg, reloadPeopleMsg, peopleNamesMsg, groupNamesMsg:
		return m, m.handleNameMsg(msg)

	case incomingMessageMsg:
		chatJID := msg.Chat
		if msg.IsReaction {
			if m.store != nil {
				if err := m.store.SaveReaction(chatJID, msg.TargetID, msg.Sender, msg.Text, msg.Time); err != nil {
					m.statusMessage = "Could not save reaction: " + err.Error()
				}
			}
			wasBottom := m.step == 1 && !m.selecting() && chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
			m.applyReaction(chatJID, msg.TargetID, msg.Sender, msg.Text)
			m.keepChatBottom(wasBottom)
			if m.step == 1 && chatJID == m.activeChat && !msg.FromMe {
				m.statusMessage = "Reaction from " + m.chatName(chatJID)
			}
			return m, m.waitForIncoming()
		}

		if msg.IsEdit || msg.IsRevoke {
			if m.store != nil {
				var err error
				if msg.IsRevoke {
					_, err = m.store.MarkDeleted(msg.TargetID)
				} else {
					_, err = m.store.EditText(msg.TargetID, msg.Text)
				}
				if err != nil {
					m.statusMessage = "Could not update message: " + err.Error()
				}
			}
			wasBottom := m.step == 1 && !m.selecting() && chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
			m.applyEdit(chatJID, msg.TargetID, msg.Text, msg.IsRevoke)
			m.keepChatBottom(wasBottom)
			m.refreshConversations()
			return m, m.waitForIncoming()
		}

		wasBottom := m.step == 1 && !m.selecting() && chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()

		record := incomingRecord(whatsapp.IncomingMessage(msg))

		inserted := true
		if m.store != nil {
			var err error
			inserted, err = m.store.Save(record)
			if err != nil {
				m.statusMessage = "Could not save message: " + err.Error()
			}
		}

		willDownload := inserted && msg.MediaType == "image" && msg.Raw != nil && record.WaID != "" && m.client != nil
		if willDownload {
			m.mediaPending[record.WaID] = true
			delete(m.mediaErrors, record.WaID)
		}

		if inserted {
			if m.step == 1 && chatJID == m.activeChat {
				m.chatMessages = append(m.chatMessages, record)
				m.keepChatBottom(wasBottom)
			} else if !msg.FromMe && !m.isArchived(chatJID) {
				// Archived chats stay quiet, like WhatsApp's "Keep chats archived".
				m.unread[chatJID]++
				m.persistUnread()
				m.statusMessage = "New message from " + m.chatName(chatJID)
			}
			m.refreshConversations()
		}

		cmd := m.waitForIncoming()
		if inserted && !msg.FromMe && m.step == 1 && chatJID == m.activeChat {
			cmd = bubbletea.Batch(cmd, m.markReadCmd(chatJID, []history.Message{record}, 1))
		}
		if willDownload {
			cmd = bubbletea.Batch(cmd, m.downloadImageCmd(record, msg.Raw))
		}
		return m, cmd

	case scheduleTickMsg:
		cmds := []bubbletea.Cmd{scheduleTick()}
		if !m.schedBusy {
			if cmd := m.sendDueCmd(); cmd != nil {
				m.schedBusy = true
				cmds = append(cmds, cmd)
			}
		}
		return m, bubbletea.Batch(cmds...)

	case checkScheduledMsg:
		m.reloadScheduled()
		if m.schedBusy {
			return m, nil
		}
		cmd := m.sendDueCmd()
		m.schedBusy = cmd != nil
		return m, cmd

	case scheduledSentMsg:
		m.schedBusy = false
		m.handleScheduledSent(msg)
		return m, nil

	case scheduledReadyMsg:
		m.reloadScheduled()
		return m, nil

	case externalSentMsg:
		m.handleExternalSent(msg)
		return m, nil

	case openChatMsg:
		return m, m.openChat(strings.TrimSpace(msg.chat))

	case voiceTickMsg:
		return m, m.handleVoiceTick()

	case audioFileMsg:
		return m, m.handleAudioFile(msg)

	case playDoneMsg:
		if m.player == msg.player {
			m.player = nil
			m.playingID = ""
			m.statusMessage = ""
		}
		return m, nil

	case playReadyMsg:
		return m, m.startPlayer(msg)

	case incomingCallMsg:
		wasBottom := m.step == 1 && !m.selecting() && m.chatScroll >= m.maxChatScroll()
		event := whatsapp.CallEvent(msg)
		switch event.Type {
		case "offer":
			m.activeCall = &event
			m.statusMessage = "Incoming WhatsApp call"
		case "end":
			if m.activeCall != nil && (event.CallID == "" || event.CallID == m.activeCall.CallID) {
				m.activeCall = nil
				m.statusMessage = "Call ended"
			}
		case "answered":
			if m.activeCall != nil && (event.CallID == "" || event.CallID == m.activeCall.CallID) {
				m.activeCall = nil
				m.statusMessage = "Call answered on another device"
			}
		}
		m.keepChatBottom(wasBottom)
		if m.step == 0 {
			m.adjustScroll()
		} else if m.step == 3 {
			m.adjustConvScroll()
		}
		return m, m.waitForCall()

	case sendMessageResult:
		m.isSending = false

		if msg.err != nil {
			m.statusMessage = "❌ Failed to send: " + msg.err.Error()
			return m, nil
		}

		timestamp := msg.time
		if timestamp.IsZero() {
			timestamp = time.Now()
		}

		record := history.Message{
			ChatJID:   msg.chatJID,
			FromMe:    true,
			Text:      msg.text,
			Timestamp: timestamp,
			WaID:      msg.msgID,

			ReplyID:     msg.replyID,
			ReplyText:   msg.replyText,
			ReplySender: msg.replySender,

			PreviewTitle: msg.previewTitle,
			PreviewURL:   msg.previewURL,
		}

		inserted := true
		if m.store != nil {
			var err error
			inserted, err = m.store.Save(record)
			if err != nil {
				m.statusMessage = "Sent, but could not save history: " + err.Error()
			}
		}

		if inserted && msg.chatJID == m.activeChat {
			m.chatMessages = append(m.chatMessages, record)
		}

		if msg.chatJID == m.activeChat {
			m.replyTo = nil
			m.messageLines = []string{""}
			m.currentLine = 0
			if !m.selecting() {
				m.chatScroll = m.maxChatScroll()
			}
		}
		m.refreshConversations()

		if m.statusMessage == "" || !strings.HasPrefix(m.statusMessage, "Sent, but") {
			m.statusMessage = "✅ Message sent"
		}

	case copyResult:
		if msg.err != nil {
			m.statusMessage = "❌ Could not copy message: " + msg.err.Error()
			return m, nil
		}
		m.statusMessage = "✅ Message copied to clipboard"

	case editResult:
		m.isSending = false
		if msg.err != nil {
			m.statusMessage = "❌ Could not edit message: " + msg.err.Error()
			return m, nil
		}
		if m.store != nil {
			if _, err := m.store.EditText(msg.targetID, msg.text); err != nil {
				m.statusMessage = "Edited, but could not save history: " + err.Error()
			}
		}
		wasBottom := m.step == 1 && !m.selecting() && msg.chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
		m.applyEdit(msg.chatJID, msg.targetID, msg.text, false)
		if msg.chatJID == m.activeChat {
			m.editing = nil
			m.messageLines, m.currentLine = []string{""}, 0
		}
		m.keepChatBottom(wasBottom)
		m.refreshConversations()
		if !strings.HasPrefix(m.statusMessage, "Edited, but") {
			m.statusMessage = "✅ Message edited"
		}

	case revokeResult:
		m.isSending = false
		if msg.err != nil {
			m.statusMessage = "❌ Could not delete message: " + msg.err.Error()
			return m, nil
		}
		if m.store != nil {
			if _, err := m.store.MarkDeleted(msg.targetID); err != nil {
				m.statusMessage = "Deleted, but could not save history: " + err.Error()
			}
		}
		wasBottom := m.step == 1 && !m.selecting() && msg.chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
		m.applyEdit(msg.chatJID, msg.targetID, "", true)
		if m.editing != nil && m.editing.WaID == msg.targetID {
			m.cancelComposer()
		}
		if m.replyTo != nil && m.replyTo.WaID == msg.targetID {
			m.replyTo = nil
		}
		m.keepChatBottom(wasBottom)
		m.refreshConversations()
		if !strings.HasPrefix(m.statusMessage, "Deleted, but") {
			m.statusMessage = "✅ Message deleted for everyone"
		}

	case reactionResult:
		if msg.err != nil {
			m.statusMessage = "❌ Reaction failed: " + msg.err.Error()
			return m, nil
		}
		if m.store != nil {
			if err := m.store.SaveReaction(msg.chatJID, msg.targetID, msg.sender, msg.emoji, time.Now()); err != nil {
				m.statusMessage = "Sent, but could not save reaction: " + err.Error()
				return m, nil
			}
		}
		wasBottom := m.step == 1 && !m.selecting() && msg.chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
		m.applyReaction(msg.chatJID, msg.targetID, msg.sender, msg.emoji)
		m.keepChatBottom(wasBottom)
		if msg.emoji == "" {
			m.statusMessage = "Reaction removed"
		} else {
			m.statusMessage = "✅ Reaction sent " + msg.emoji
		}

	case mediaResult:
		wasBottom := m.step == 1 && msg.chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
		delete(m.mediaPending, msg.waID)
		quiet := m.backfilling[msg.waID]
		delete(m.backfilling, msg.waID)
		next := m.nextImageDownloads(1)
		if msg.err != nil {
			hasMedia := m.hasMediaPath(msg.waID)
			if !hasMedia && m.store != nil {
				if path, err := m.store.MediaPath(msg.waID); err == nil && path != "" {
					hasMedia = true
				}
			}
			if !hasMedia {
				m.mediaErrors[msg.waID] = "download failed"
				if m.step == 1 && msg.chatJID == m.activeChat && !quiet {
					m.statusMessage = "❌ Could not download image: " + msg.err.Error()
				}
			}
			m.keepChatBottom(wasBottom)
			return m, next
		}

		if m.store != nil {
			if err := m.store.SetMediaPath(msg.waID, msg.mediaType, msg.path, msg.mediaName); err != nil {
				m.statusMessage = "Image saved, but could not update history: " + err.Error()
			}
		}
		delete(m.mediaErrors, msg.waID)
		if msg.note != "" && m.step == 1 && msg.chatJID == m.activeChat && !quiet {
			m.statusMessage = "⚠️ " + msg.note
		}
		if m.step == 1 && msg.chatJID == m.activeChat {
			for i := range m.chatMessages {
				if m.chatMessages[i].WaID != msg.waID {
					continue
				}
				m.chatMessages[i].MediaType = msg.mediaType
				m.chatMessages[i].MediaPath = msg.path
				m.chatMessages[i].MediaName = msg.mediaName
				break
			}
			if m.statusMessage == "" && !quiet {
				m.statusMessage = "✅ Image loaded"
			}
			if maxScroll := m.maxChatScroll(); m.chatScroll > maxScroll {
				m.chatScroll = maxScroll
			}
			m.keepChatBottom(wasBottom)
		}
		if next != nil {
			return m, next
		}

	case mediaSaveResult:
		m.isSavingMedia = false
		if msg.err != nil {
			m.openAfterSave = false
			m.statusMessage = "❌ Could not save media: " + msg.err.Error()
			return m, nil
		}

		wasBottom := m.step == 1 && msg.chatJID == m.activeChat && m.chatScroll >= m.maxChatScroll()
		if msg.cachedPath != "" && msg.waID != "" {
			if m.store != nil {
				if err := m.store.SetMediaPath(msg.waID, msg.mediaType, msg.cachedPath, msg.mediaName); err != nil {
					m.statusMessage = "Saved to " + msg.path + " (history update failed)"
					m.keepChatBottom(wasBottom)
					if m.openAfterSave {
						return m, m.openSavedDocument(msg.path)
					}
					return m, nil
				}
			}
			if m.step == 1 && msg.chatJID == m.activeChat {
				for i := range m.chatMessages {
					if m.chatMessages[i].WaID != msg.waID {
						continue
					}
					m.chatMessages[i].MediaPath = msg.cachedPath
					m.chatMessages[i].MediaName = msg.mediaName
					break
				}
			}
			delete(m.mediaPending, msg.waID)
			delete(m.mediaErrors, msg.waID)
			m.gallerySaved(msg.waID, msg.cachedPath)
		}
		if m.openAfterSave {
			m.keepChatBottom(wasBottom)
			return m, m.openSavedDocument(msg.path)
		}
		m.statusMessage = "✅ Saved to " + msg.path
		m.keepChatBottom(wasBottom)

	case openFileResult:
		m.openingFile = false
		if msg.err != nil {
			m.statusMessage = "❌ Could not open " + filepath.Base(msg.path) + ": " + msg.err.Error()
			return m, nil
		}
		m.statusMessage = "✅ Opened " + filepath.Base(msg.path)

	case transferProgressMsg:
		return m, m.handleTransferProgress(msg)

	case transferDoneMsg:
		return m, m.handleTransferDone(msg)

	case settingsResult:
		m.handleSettingsResult(msg)
		return m, nil

	case settingsEventMsg:
		m.applySettings(msg)
		return m, m.waitForSettings()

	case galleryThumbsMsg:
		m.handleGalleryThumbs(msg)
		return m, nil

	case editorDoneMsg:
		m.handleEditorDone(msg)
		return m, nil

	case pasteResult:
		m.handlePasteResult(msg)
		return m, nil

	case forwardResult:
		m.handleForwardResult(msg)
		return m, nil

	case groupInfoMsg:
		m.handleGroupInfo(msg)
		return m, nil

	case receiptEventMsg:
		m.handleReceipt(msg)
		return m, m.waitForReceipts()

	case exportResult:
		m.handleExportResult(msg)
		return m, nil

	case pickDirMsg:
		m.handlePickDir(msg)
		return m, nil

	case fileSendResult:
		m.isUploading = false
		if msg.err != nil {
			if cmd, ok := m.continueBatch(msg); ok {
				return m, cmd
			}
			m.statusMessage = "❌ File send failed: " + msg.err.Error()
			return m, nil
		}

		timestamp := msg.time
		if timestamp.IsZero() {
			timestamp = time.Now()
		}

		record := history.Message{
			ChatJID:   msg.chatJID,
			FromMe:    true,
			Text:      msg.text,
			Timestamp: timestamp,
			WaID:      msg.msgID,
			MediaType: msg.mediaType,
			MediaPath: msg.mediaPath,
			MediaName: msg.mediaName,
		}

		inserted := true
		if m.store != nil {
			var err error
			inserted, err = m.store.Save(record)
			if err != nil {
				m.statusMessage = "Sent, but could not save history: " + err.Error()
			} else if !inserted && msg.msgID != "" {
				if err := m.store.SetMediaPath(msg.msgID, msg.mediaType, msg.mediaPath, msg.mediaName); err != nil {
					m.statusMessage = "Sent, but could not update history: " + err.Error()
				}
			}
		}

		if msg.msgID != "" && msg.mediaPath != "" {
			delete(m.mediaPending, msg.msgID)
			delete(m.mediaErrors, msg.msgID)
		}

		if msg.chatJID == m.activeChat {
			if inserted {
				m.chatMessages = append(m.chatMessages, record)
			} else if msg.msgID != "" {
				for i := range m.chatMessages {
					if m.chatMessages[i].WaID != msg.msgID {
						continue
					}
					m.chatMessages[i].MediaType = msg.mediaType
					m.chatMessages[i].MediaPath = msg.mediaPath
					m.chatMessages[i].MediaName = msg.mediaName
					break
				}
			}
			if !m.selecting() {
				m.chatScroll = m.maxChatScroll()
			}
		}
		m.refreshConversations()

		if msg.warn != "" {
			m.statusMessage = "⚠️ " + msg.warn
		} else if m.statusMessage == "" || !strings.HasPrefix(m.statusMessage, "Sent, but") {
			m.statusMessage = "✅ File sent"
		}
		if cmd, ok := m.continueBatch(msg); ok {
			return m, cmd
		}

	case archiveEventMsg:
		m.archived[msg.Chat] = msg.Archived
		if msg.Archived {
			delete(m.unread, msg.Chat)
			m.persistUnread()
		}
		m.refreshConversations()
		m.adjustConvScroll()
		return m, m.waitForArchive()

	case readEventMsg:
		if _, ok := m.unread[msg.Chat]; ok {
			delete(m.unread, msg.Chat)
			m.persistUnread()
			m.refreshConversations()
		}
		return m, m.waitForRead()

	case markReadResultMsg:
		if msg.err != nil {
			if msg.restore > 0 {
				m.unread[msg.chat] += msg.restore
			}
			m.statusMessage = "⚠️ Could not mark chat read: " + msg.err.Error()
		} else {
			delete(m.unread, msg.chat)
		}
		if msg.err == nil || msg.restore > 0 {
			m.persistUnread()
		}
		m.refreshConversations()
		return m, nil

	case archiveResult:
		m.isArchiving = false
		if msg.err != nil {
			m.statusMessage = "❌ Could not update archive: " + msg.err.Error()
			return m, nil
		}
		m.archived[msg.chatJID] = msg.archived
		if msg.archived {
			delete(m.unread, msg.chatJID)
			m.persistUnread()
			m.statusMessage = "✅ Archived " + m.chatName(msg.chatJID)
		} else {
			m.statusMessage = "✅ Unarchived " + m.chatName(msg.chatJID)
		}
		if !msg.synced {
			m.statusMessage += " on this device only (couldn't sync with your phone)"
		}
		m.refreshConversations()
		m.adjustConvScroll()

	case rejectCallResult:
		if msg.err != nil {
			m.statusMessage = "❌ Could not reject call: " + msg.err.Error()
		} else {
			m.statusMessage = "✅ Call rejected"
		}

	case openWhatsAppResult:
		if msg.err != nil {
			m.statusMessage = "❌ Could not open WhatsApp: " + msg.err.Error()
		} else {
			m.statusMessage = "✅ Opened WhatsApp chat"
		}
	}

	return m, nil
}

// appendInput adds text to the current input line.
// typedText drops control characters from typed runes. Windows consoles can
// report modifier keys such as Shift as NUL runes, which would otherwise end up
// invisibly inside file paths and messages.
func typedText(runes []rune) string {
	var b strings.Builder
	for _, r := range runes {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (m *Model) appendInput(text string) {
	if len(m.messageLines) == 0 {
		m.messageLines = []string{""}
		m.currentLine = 0
	}
	if m.currentLine >= len(m.messageLines) {
		m.currentLine = len(m.messageLines) - 1
	}
	m.messageLines[m.currentLine] += text
}

// deleteInputRune removes the last character of the current input line (a
// whole grapheme, so ❤️ or 👩‍💻 go in one press), or merges
// the line into the previous one when it is empty.
func (m *Model) deleteInputRune() {
	if len(m.messageLines) == 0 {
		m.messageLines = []string{""}
		m.currentLine = 0
		return
	}
	if m.currentLine >= len(m.messageLines) {
		m.currentLine = len(m.messageLines) - 1
	}

	if line := m.messageLines[m.currentLine]; line != "" {
		m.messageLines[m.currentLine] = dropLastGrapheme(line)
		return
	}

	if m.currentLine > 0 {
		m.messageLines = m.messageLines[:m.currentLine]
		m.currentLine--
	}
}

// dropLastGrapheme removes the last user-perceived character from s.
func dropLastGrapheme(s string) string {
	last := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		last, _ = g.Positions()
	}
	return s[:last]
}
