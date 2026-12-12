package whatsapp

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// ReadEvent reports that another device marked messages in a chat as read.
type ReadEvent struct {
	Chat string
	IDs  []string
}

// ListenRead streams read receipts from the phone and other linked devices.
// Those receipts are how the badge stays in sync when a chat is read away
// from the TUI.
func ListenRead(client *whatsmeow.Client) <-chan ReadEvent {
	ch := make(chan ReadEvent, 100)
	client.AddEventHandler(func(evt interface{}) {
		receipt, ok := evt.(*events.Receipt)
		if !ok || !fromOtherDevice(receipt) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		chat := keyForJID(ctx, client, receipt.Chat)
		if chat == "" {
			return
		}
		ids := make([]string, 0, len(receipt.MessageIDs))
		for _, id := range receipt.MessageIDs {
			ids = append(ids, string(id))
		}
		select {
		case ch <- ReadEvent{Chat: chat, IDs: ids}:
		default:
		}
	})
	return ch
}

func fromOtherDevice(receipt *events.Receipt) bool {
	switch receipt.Type {
	case types.ReceiptTypeReadSelf:
		return true
	case types.ReceiptTypeRead:
		// Read receipts sent by our phone carry our own JID as the sender.
		return receipt.IsFromMe
	default:
		return false
	}
}

// MarkRead sends read receipts for incoming messages in a chat. idsBySender is
// keyed by the sender's chat key, with an empty key for direct chats; WhatsApp
// requires one receipt per sender.
func MarkRead(ctx context.Context, client *whatsmeow.Client, chat string, idsBySender map[string][]string, at time.Time) error {
	if client == nil || len(idsBySender) == 0 {
		return nil
	}
	jid, err := chatJID(chat)
	if err != nil {
		return err
	}
	if at.IsZero() {
		at = time.Now()
	}

	for sender, ids := range idsBySender {
		messageIDs := make([]types.MessageID, 0, len(ids))
		for _, id := range ids {
			if id != "" {
				messageIDs = append(messageIDs, types.MessageID(id))
			}
		}
		if len(messageIDs) == 0 {
			continue
		}

		var senderJID types.JID
		if sender != "" && needsSender(jid.Server) {
			senderJID, err = chatJID(sender)
			if err != nil {
				continue
			}
		}
		if err := client.MarkRead(ctx, messageIDs, at, jid, senderJID); err != nil {
			return err
		}
	}
	return nil
}

// needsSender reports which chats require the message sender in the receipt.
// WhatsApp uses a plain receipt for direct chats and newsletters, and a
// participant-tagged one for groups.
func needsSender(server string) bool {
	switch server {
	case types.DefaultUserServer, types.HiddenUserServer, types.MessengerServer, types.NewsletterServer:
		return false
	default:
		return true
	}
}
