package tui

import (
	"context"
	"fmt"
	"time"

	bubbletea "github.com/charmbracelet/bubbletea"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"
)

type readEventMsg whatsapp.ReadEvent

// waitForRead turns the next read receipt from another device into a message.
// It is re-armed after each one so the badge keeps following the phone.
func (m Model) waitForRead() bubbletea.Cmd {
	if m.readEvents == nil {
		return nil
	}
	return func() bubbletea.Msg {
		event, ok := <-m.readEvents
		if !ok {
			return nil
		}
		return readEventMsg(event)
	}
}

type markReadResultMsg struct {
	chat    string
	err     error
	restore int // unread to add back if the receipt could not be sent
}

// markReadCmd sends read receipts in the background. The local unread count is
// only cleared after WhatsApp accepts the receipt, so the bar cannot claim a
// chat is read while the phone still shows it unread.
func (m *Model) markReadCmd(chat string, messages []history.Message, restoreOnError int) bubbletea.Cmd {
	client := m.client
	bySender := make(map[string][]string)
	for _, msg := range messages {
		if msg.FromMe || msg.WaID == "" {
			continue
		}
		bySender[msg.SenderJID] = append(bySender[msg.SenderJID], msg.WaID)
	}

	return func() bubbletea.Msg {
		if client == nil || !client.IsConnected() {
			return markReadResultMsg{chat: chat, err: fmt.Errorf("not connected"), restore: restoreOnError}
		}
		if len(bySender) == 0 {
			return markReadResultMsg{chat: chat}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := whatsapp.MarkRead(ctx, client, chat, bySender, time.Now())
		return markReadResultMsg{chat: chat, err: err, restore: restoreOnError}
	}
}
