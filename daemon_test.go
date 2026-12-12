package main

import (
	"testing"

	"whatsapp-tui/whatsapp"
)

func TestOmarchyNotificationArgs(t *testing.T) {
	args := omarchyNotificationArgs(
		"Avery Stone", "<b>2 new messages</b><br/>draft ready", "/icon.png",
		"/opt/whatsapp-tui", "/home/ashank/.local/share/whatsapp", "12025550199",
	)
	want := []string{
		"--app-name", "WhatsApp",
		"-g", "󰖣",
		"-i", "/icon.png",
		"-t", "7000",
		"Avery Stone", "<b>2 new messages</b><br/>draft ready",
		"--action", "Open chat", "/opt/whatsapp-tui",
		"--dir", "/home/ashank/.local/share/whatsapp", "open", "12025550199",
	}
	if len(args) != len(want) {
		t.Fatalf("got %q, want %q", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("got %q, want %q", args, want)
		}
	}
}

func TestDaemonNotifiesOnlyNewMessagesFromOthers(t *testing.T) {
	from := whatsapp.IncomingMessage{Chat: "15550001", Text: "hi"}
	own := from
	own.FromMe = true
	reaction := from
	reaction.IsReaction = true
	edit := from
	edit.IsEdit = true
	revoke := from
	revoke.IsRevoke = true
	for name, c := range map[string]struct {
		msg      whatsapp.IncomingMessage
		inserted bool
		archived bool
		want     bool
	}{
		"new from other":      {from, true, false, true},
		"duplicate":           {from, false, false, false},
		"archived chat":       {from, true, true, false},
		"own, sent on phone":  {own, true, false, false},
		"reaction":            {reaction, false, false, false},
		"edit":                {edit, true, false, false},
		"delete for everyone": {revoke, true, false, false},
	} {
		if got := shouldNotify(c.msg, c.inserted, c.archived); got != c.want {
			t.Errorf("%s: shouldNotify = %v, want %v", name, got, c.want)
		}
	}
}
