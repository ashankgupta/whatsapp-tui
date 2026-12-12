package whatsapp

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestNeedsSender(t *testing.T) {
	for _, server := range []string{types.DefaultUserServer, types.HiddenUserServer, types.MessengerServer, types.NewsletterServer} {
		if needsSender(server) {
			t.Errorf("unexpected sender for %s", server)
		}
	}
	if !needsSender(types.GroupServer) || !needsSender(types.BroadcastServer) {
		t.Error("group and broadcast receipts need a sender")
	}
}

func TestFromOtherDevice(t *testing.T) {
	if !fromOtherDevice(&events.Receipt{Type: types.ReceiptTypeReadSelf}) {
		t.Error("read-self receipts come from another device")
	}
	if !fromOtherDevice(&events.Receipt{Type: types.ReceiptTypeRead, MessageSource: types.MessageSource{IsFromMe: true}}) {
		t.Error("read receipts from our own device come from another device")
	}
	if fromOtherDevice(&events.Receipt{Type: types.ReceiptTypeRead, MessageSource: types.MessageSource{Sender: types.NewJID("123", types.DefaultUserServer)}}) {
		t.Error("a recipient reading our message is not our own device")
	}
	if fromOtherDevice(&events.Receipt{Type: types.ReceiptTypeDelivered}) {
		t.Error("delivery receipts are not read receipts")
	}
}
