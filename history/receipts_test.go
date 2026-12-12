package history

import (
	"path/filepath"
	"testing"
	"time"
)

func TestReceiptsKeepHighestStatus(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t0 := time.Unix(1_800_000_000, 0)
	s.SaveReceipt("m1", "111", ReceiptDelivered, t0)
	s.SaveReceipt("m1", "111", ReceiptRead, t0.Add(time.Minute))
	s.SaveReceipt("m1", "111", ReceiptDelivered, t0.Add(2*time.Minute)) // late: ignored
	s.SaveReceipt("m1", "222", ReceiptDelivered, t0)
	got, err := s.Receipts("m1")
	if err != nil || len(got) != 2 {
		t.Fatalf("Receipts = %+v, %v", got, err)
	}
	if got[0].User != "111" || got[0].Status != ReceiptRead || !got[0].Time.Equal(t0.Add(time.Minute)) {
		t.Errorf("first = %+v, want 111 read at +1m", got[0])
	}
}

func TestStarAndNewColumns(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Save(Message{ChatJID: "1", Text: "see https://go.dev", Timestamp: time.Now(), WaID: "w1",
		Forwarded: true, PreviewTitle: "The Go Programming Language", PreviewURL: "https://go.dev"})
	if changed, err := s.SetStarred("w1", true); !changed || err != nil {
		t.Fatalf("SetStarred = %v, %v", changed, err)
	}
	if changed, _ := s.SetStarred("w1", true); changed {
		t.Error("starring twice reported a change")
	}
	all, err := s.AllMessages("1")
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	m := all[0]
	if !m.Starred || !m.Forwarded || m.PreviewTitle != "The Go Programming Language" || m.PreviewURL != "https://go.dev" {
		t.Errorf("round trip lost fields: %+v", m)
	}
}
