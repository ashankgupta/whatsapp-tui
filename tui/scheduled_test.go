package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"whatsapp-tui/history"
)

func TestSendDue(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.Local)

	add := func(chat, text string, at time.Time) int64 {
		id, err := store.AddScheduled(history.Scheduled{ChatJID: chat, Text: text, SendAt: at})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	due := add("111", "due now", now.Add(-time.Minute))
	future := add("222", "later", now.Add(time.Hour))
	stale := add("333", "too late", now.Add(-7*time.Hour))
	flaky := add("444", "fails", now.Add(-2*time.Minute))

	var sent []string
	ids := 0
	newID := func() string { ids++; return fmt.Sprintf("ID%d", ids) }
	send := func(_ context.Context, item history.Scheduled, id string) (history.Message, error) {
		if item.ChatJID == "444" {
			return history.Message{}, errors.New("offline")
		}
		sent = append(sent, item.Text+"@"+id)
		return history.Message{ChatJID: item.ChatJID, Text: item.Text, WaID: id}, nil
	}

	results := sendDue(context.Background(), store, now, newID, send)
	if len(sent) != 1 || sent[0] != "due now@ID2" && sent[0] != "due now@ID1" {
		t.Fatalf("sent %v", sent)
	}
	var missed, failed int
	for _, r := range results {
		if r.Missed {
			missed++
		}
		if r.Err != nil {
			failed++
			if !r.Retry {
				t.Errorf("first failure should be retried")
			}
		}
	}
	if missed != 1 || failed != 1 {
		t.Fatalf("missed=%d failed=%d, results %+v", missed, failed, results)
	}

	status := func(id int64) string {
		item, _, _ := store.GetScheduled(id)
		return item.Status
	}
	if status(due) != history.ScheduledSent || status(future) != history.ScheduledPending ||
		status(stale) != history.ScheduledMissed || status(flaky) != history.ScheduledPending {
		t.Fatalf("statuses: %s %s %s %s", status(due), status(future), status(stale), status(flaky))
	}

	// Running again doesn't resend; the flaky one keeps its message ID and
	// gives up after three attempts.
	sent = nil
	first, _, _ := store.GetScheduled(flaky)
	sendDue(context.Background(), store, now, newID, send)
	sendDue(context.Background(), store, now, newID, send)
	again, _, _ := store.GetScheduled(flaky)
	if len(sent) != 0 {
		t.Fatalf("resent: %v", sent)
	}
	if again.WaID != first.WaID || again.Status != history.ScheduledFailed || again.Attempts != 3 {
		t.Fatalf("flaky after retries: %+v (first ID %s)", again, first.WaID)
	}

	// A message claimed by a sender that died is picked up again later.
	stuck := add("555", "stuck", now.Add(-time.Minute))
	if ok, _, _ := store.ClaimScheduled(stuck, "STUCK", now.Add(-20*time.Minute)); !ok {
		t.Fatal("claim failed")
	}
	sent = nil
	sendDue(context.Background(), store, now, newID, send)
	if len(sent) != 1 || sent[0] != "stuck@STUCK" {
		t.Fatalf("stuck message: sent %v", sent)
	}

	// Two senders racing: only one claim wins.
	race := add("666", "race", now.Add(-time.Minute))
	a, _, _ := store.ClaimScheduled(race, "A", now)
	b, _, _ := store.ClaimScheduled(race, "B", now)
	if !a || b {
		t.Fatalf("both or neither claimed: %v %v", a, b)
	}

	// Missed and failed ones can be rescheduled or cancelled.
	if ok, _ := store.RescheduleScheduled(stale, now.Add(time.Hour)); !ok || status(stale) != history.ScheduledPending {
		t.Fatal("reschedule missed failed")
	}
	if ok, _ := store.CancelScheduled(future); !ok || status(future) != history.ScheduledCancelled {
		t.Fatal("cancel failed")
	}
	if ok, _ := store.CancelScheduled(due); ok {
		t.Fatal("cancelled a sent message")
	}
	list, _ := store.ListScheduled("")
	for _, item := range list {
		if item.Status == history.ScheduledSent || item.Status == history.ScheduledCancelled {
			t.Fatalf("list shows finished item %+v", item)
		}
	}
}
