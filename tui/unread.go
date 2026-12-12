package tui

import (
	"encoding/json"
	"os"
)

// loadUnread restores the unread counts left by the last run. A missing or
// damaged file just starts with an empty badge; it is never fatal.
func loadUnread(path string) map[string]int {
	counts := make(map[string]int)
	if path == "" {
		return counts
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return counts
	}
	var saved map[string]int
	if err := json.Unmarshal(data, &saved); err != nil {
		return counts
	}
	for chat, n := range saved {
		if chat != "" && n > 0 {
			counts[chat] = n
		}
	}
	return counts
}

// saveUnread writes the counts atomically, so a reader can never see a
// half-written file while the bar widget polls it.
func saveUnread(path string, counts map[string]int) {
	if path == "" {
		return
	}
	clean := make(map[string]int, len(counts))
	for chat, n := range counts {
		if chat != "" && n > 0 {
			clean[chat] = n
		}
	}
	data, err := json.Marshal(clean)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// persistUnread mirrors the in-memory badge counts to disk for the bar widget.
func (m *Model) persistUnread() {
	saveUnread(m.unreadPath, m.unread)
}

// AddUnread records one incoming message for a chat. Command-line runs and
// the background daemon use it when the TUI is closed, so messages they
// receive still show on the bar.
func AddUnread(path, chat string) {
	if path == "" || chat == "" {
		return
	}
	counts := loadUnread(path)
	counts[chat]++
	saveUnread(path, counts)
}

// ClearUnread removes a chat's badge count after another device marks it read.
func ClearUnread(path, chat string) {
	if path == "" || chat == "" {
		return
	}
	counts := loadUnread(path)
	if _, ok := counts[chat]; !ok {
		return
	}
	delete(counts, chat)
	saveUnread(path, counts)
}
