package tui

// Sending scheduled messages when they come due. The open app checks every
// few seconds; with the app closed, the background timer runs
// `whatsapp-tui schedule run` every minute. Both call SendDue, and
// history.ClaimScheduled makes sure only one of them sends each message.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"

	"whatsapp-tui/history"
)

// MaxLate is how overdue a scheduled message may be and still go out on its
// own. Older ones (the computer was off) are set aside as missed, so a
// "good morning" doesn't arrive in the evening; the user can still send them.
const MaxLate = 6 * time.Hour

// maxAttempts is how often sending is tried before giving up.
const maxAttempts = 3

// ScheduledDir holds copies of files waiting to be sent, so the message
// still works if the original is moved or deleted.
const ScheduledDir = "scheduled"

// ScheduledResult is what happened to one due scheduled message.
type ScheduledResult struct {
	Item   history.Scheduled
	Record history.Message // the sent message
	Missed bool            // too late; set aside instead of sent
	Err    error           // sending failed (Retry tells whether it will be tried again)
	Retry  bool
}

// SendDue sends every scheduled message whose time has come.
func SendDue(ctx context.Context, client *whatsmeow.Client, store *history.Store, now time.Time) []ScheduledResult {
	if client == nil || store == nil {
		return nil
	}
	return sendDue(ctx, store, now,
		func() string { return string(client.GenerateMessageID()) },
		func(ctx context.Context, item history.Scheduled, id string) (history.Message, error) {
			if item.FilePath != "" {
				return SendFile(ctx, client, store, item.ChatJID, item.FilePath, item.Text, id)
			}
			return SendText(ctx, client, store, item.ChatJID, item.Text, id)
		})
}

type scheduledSender func(ctx context.Context, item history.Scheduled, id string) (history.Message, error)

func sendDue(ctx context.Context, store *history.Store, now time.Time, newID func() string, send scheduledSender) []ScheduledResult {
	// A sender that stopped halfway (the computer went to sleep) left its
	// messages claimed; put them back. They keep their message ID, so if the
	// first try did reach WhatsApp the retry is dropped as a duplicate.
	_ = store.RecoverScheduled(now.Add(-10 * time.Minute))

	due, err := store.DueScheduled(now)
	if err != nil {
		return []ScheduledResult{{Err: fmt.Errorf("could not read scheduled messages: %w", err)}}
	}

	var results []ScheduledResult
	for _, item := range due {
		if ctx.Err() != nil {
			break
		}
		if now.Sub(item.SendAt) > MaxLate {
			if err := store.MissScheduled(item.ID); err == nil {
				item.Status = history.ScheduledMissed
				results = append(results, ScheduledResult{Item: item, Missed: true})
			}
			continue
		}

		claimed, id, err := store.ClaimScheduled(item.ID, newID(), now)
		if err != nil || !claimed {
			continue // someone else is sending it
		}
		item.WaID = id
		item.Attempts++

		if item.FilePath != "" && !fileExists(item.FilePath) {
			reason := "the file to send is gone"
			_ = store.FailScheduled(item.ID, reason, false)
			results = append(results, ScheduledResult{Item: item, Err: errors.New(reason)})
			continue
		}

		record, err := send(ctx, item, id)
		if err != nil && !errors.Is(err, ErrNotSaved) {
			retry := item.Attempts < maxAttempts
			_ = store.FailScheduled(item.ID, err.Error(), retry)
			results = append(results, ScheduledResult{Item: item, Err: err, Retry: retry})
			continue
		}
		_ = store.FinishScheduled(item.ID)
		item.Status = history.ScheduledSent
		removeScheduledFile(item.FilePath)
		results = append(results, ScheduledResult{Item: item, Record: record})
	}
	return results
}

// KeepScheduledFile copies a file into ScheduledDir and returns the copy's
// path, so it can be sent later even if the original changes.
func KeepScheduledFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a folder, not a file", path)
	}
	dir, err := filepath.Abs(ScheduledDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(path)))
	if err := copyFile(path, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// removeScheduledFile deletes a copy made by KeepScheduledFile.
func removeScheduledFile(path string) {
	if path == "" {
		return
	}
	dir, err := filepath.Abs(ScheduledDir)
	if err != nil {
		return
	}
	if abs, err := filepath.Abs(path); err == nil && strings.HasPrefix(abs, dir+string(filepath.Separator)) {
		_ = os.Remove(abs)
	}
}

// ForgetScheduled cancels a scheduled message and deletes its file copy.
func ForgetScheduled(store *history.Store, id int64) (bool, error) {
	item, found, err := store.GetScheduled(id)
	if err != nil || !found {
		return false, err
	}
	ok, err := store.CancelScheduled(id)
	if ok {
		removeScheduledFile(item.FilePath)
	}
	return ok, err
}

// ScheduledSummary describes a scheduled message in one line.
func ScheduledSummary(item history.Scheduled) string {
	text := singleLine(item.Text)
	if item.FilePath != "" {
		name := filepath.Base(item.FilePath)
		if _, rest, ok := strings.Cut(name, "-"); ok {
			name = rest // drop the timestamp KeepScheduledFile added
		}
		if text != "" {
			return "[file] " + name + " — " + text
		}
		return "[file] " + name
	}
	return text
}
