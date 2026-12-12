package tui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnreadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unread.json")

	if got := loadUnread(path); len(got) != 0 {
		t.Fatalf("missing file should give no unread counts, got %v", got)
	}

	saveUnread(path, map[string]int{"12345": 2, "abc@g.us": 1, "empty": 0, "": 5})
	got := loadUnread(path)
	if len(got) != 2 || got["12345"] != 2 || got["abc@g.us"] != 1 {
		t.Fatalf("unexpected unread counts: %v", got)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temporary file was left behind: %v", err)
	}
}

func TestAddUnread(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unread.json")

	AddUnread(path, "12345")
	AddUnread(path, "12345")
	AddUnread(path, "abc@g.us")

	got := loadUnread(path)
	if got["12345"] != 2 || got["abc@g.us"] != 1 {
		t.Fatalf("unexpected unread counts: %v", got)
	}
}

func TestLoadUnreadIgnoresBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unread.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadUnread(path); len(got) != 0 {
		t.Fatalf("damaged file should give no unread counts, got %v", got)
	}
}
