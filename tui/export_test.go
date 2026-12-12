package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"
)

func exportStore(t *testing.T, chat string) *history.Store {
	t.Helper()
	store, err := history.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	day1 := time.Date(2026, 12, 9, 9, 5, 0, 0, time.Local)
	for _, msg := range []history.Message{
		{ChatJID: chat, Text: "Morning!\nSecond line", Timestamp: day1, WaID: "e1"},
		{ChatJID: chat, Text: "Here you go", FromMe: true, Timestamp: day1.Add(time.Minute), WaID: "e2", ReplyID: "e1", ReplyText: "Morning!", ReplySender: chat, Forwarded: true},
		{ChatJID: chat, MediaType: "document", MediaName: "plan.pdf", Timestamp: day1.Add(24 * time.Hour), WaID: "e3"},
	} {
		if _, err := store.Save(msg); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func TestExportChat(t *testing.T) {
	t.Chdir(t.TempDir())
	m := syntheticModel(100, 30, 1)
	m.store = exportStore(t, m.activeChat)

	for _, format := range []string{"", "txt"} {
		cmd := m.commandExport(format)
		if cmd == nil {
			t.Fatalf("export %q: %s", format, m.statusMessage)
		}
		res := cmd().(exportResult)
		if res.err != nil || res.count != 3 {
			t.Fatalf("export %q: %+v", format, res)
		}
		m.handleExportResult(res)
		if !strings.HasPrefix(m.statusMessage, "✅ Exported 3 messages to downloads/Avery Stone - ") {
			t.Errorf("status = %q", m.statusMessage)
		}
		data, err := os.ReadFile(res.path)
		if err != nil {
			t.Fatal(err)
		}
		out := string(data)
		wants := []string{"Avery Stone: Morning!", "You:", "[file] plan.pdf", "forwarded"}
		if format == "" {
			wants = []string{"# Chat with Avery Stone", "## Wednesday, 9 December 2026", "## Thursday, 10 December 2026",
				"**09:05 Avery Stone:**", "Morning!  \nSecond line", "**09:06 You:** _(forwarded)_", "> Avery Stone: Morning!", "plan.pdf"}
		} else {
			wants = append(wants, "[09/12/2026, 09:05] Avery Stone: Morning!", "(replying to Avery Stone: Morning!)")
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("export %q is missing %q:\n%s", format, want, out)
			}
		}
	}
	if m.commandExport("pdf"); !strings.Contains(m.statusMessage, "/export txt") {
		t.Errorf("bad format status = %q", m.statusMessage)
	}
}

func TestSafeFileName(t *testing.T) {
	for in, want := range map[string]string{"Mom ❤️": "Mom ❤️", `a/b\c:d*e?`: "a_b_c_d_e_", "  ..  ": "chat", "": "chat"} {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
