package whatsapp

import (
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

func TestPhoneKeyMapsOwnLID(t *testing.T) {
	own := types.NewJID("15550001111", types.DefaultUserServer)
	client := &whatsmeow.Client{Store: &store.Device{ID: &own, LID: types.NewJID("201600001162", types.HiddenUserServer)}}
	for in, want := range map[string]string{
		"201600001162@lid":   "15550001111", // our LID, as other phones quote us
		"201600001162:3@lid": "15550001111", // with a device part
		"999900000000@lid":   "999900000000@lid",
		"15550002222":        "15550002222",
		"123-456@g.us":       "123-456@g.us",
		"":                   "",
	} {
		if got := phoneKey(client, in); got != want {
			t.Errorf("phoneKey(%q) = %q, want %q", in, got, want)
		}
	}
	if got := phoneKey(nil, "201600001162@lid"); got != "201600001162@lid" {
		t.Errorf("nil client changed the key: %q", got)
	}
}
