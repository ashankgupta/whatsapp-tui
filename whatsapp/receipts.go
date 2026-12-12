package whatsapp

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Receipt statuses, matching history.ReceiptDelivered/Read/Played.
const (
	ReceiptDelivered = 1
	ReceiptRead      = 2
	ReceiptPlayed    = 3
)

// ReceiptEvent says that someone received, read or played our messages.
// ListenRead handles our own devices' read receipts; this is for others'.
type ReceiptEvent struct {
	Chat       string
	User       string // phone number (or JID) of who sent the receipt
	MessageIDs []string
	Status     int
	Time       time.Time
}

// receiptStatus maps a receipt type to a status, or 0 when it isn't a
// delivery, read or played receipt from someone else.
func receiptStatus(t types.ReceiptType) int {
	switch t {
	case types.ReceiptTypeDelivered:
		return ReceiptDelivered
	case types.ReceiptTypeRead:
		return ReceiptRead
	case types.ReceiptTypePlayed:
		return ReceiptPlayed
	}
	return 0
}

// ListenReceipts streams delivery, read and played receipts for our messages.
func ListenReceipts(client *whatsmeow.Client) <-chan ReceiptEvent {
	ch := make(chan ReceiptEvent, 200)
	client.AddEventHandler(func(evt any) {
		e, ok := evt.(*events.Receipt)
		if !ok || e.IsFromMe {
			return
		}
		status := receiptStatus(e.Type)
		if status == 0 || len(e.MessageIDs) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ev := ReceiptEvent{
			Chat:   keyForJID(ctx, client, e.Chat),
			User:   keyForJID(ctx, client, e.Sender.ToNonAD()),
			Status: status,
			Time:   e.Timestamp,
		}
		for _, id := range e.MessageIDs {
			ev.MessageIDs = append(ev.MessageIDs, string(id))
		}
		select {
		case ch <- ev:
		default:
		}
	})
	return ch
}
