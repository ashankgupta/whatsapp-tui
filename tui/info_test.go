package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestMessageInfoShowsReceipts(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := syntheticModel(100, 30, 1)
	m.store = store
	i := len(m.chatMessages) - 1
	m.chatMessages[i].FromMe, m.chatMessages[i].WaID = true, "mine"

	m.showMessageInfo(i)
	if !strings.Contains(ansi.Strip(m.View()), "No delivery or read receipts yet") {
		t.Error("empty receipts are not explained")
	}
	sent := m.chatMessages[i].Timestamp
	m.handleReceipt(receiptEventMsg{Chat: m.activeChat, User: m.activeChat, MessageIDs: []string{"mine"},
		Status: whatsapp.ReceiptRead, Time: sent.Add(2 * time.Minute)})
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Read") || !strings.Contains(view, "Avery Stone  "+sent.Add(2*time.Minute).Format("15:04")) {
		t.Errorf("receipt not shown in the open card")
	}
	if got := len(strings.Split(m.View(), "\n")); got != 30 {
		t.Errorf("view has %d lines", got)
	}
	m.handleInfoKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if m.info != nil {
		t.Error("Esc did not close the card")
	}
}

func TestGroupInfoCardScrollsWithinBudget(t *testing.T) {
	for _, h := range []int{14, 24, 40} {
		m := syntheticModel(90, h, 1)
		m.activeChat = "123-456@g.us"
		m.commandInfo()
		g := whatsapp.Group{Name: "Team", Topic: "Weekly plans", Owner: "15550001"}
		for n := 0; n < 40; n++ {
			g.Members = append(g.Members, whatsapp.GroupMember{Key: fmt.Sprint(15550000 + n), Admin: n == 3})
		}
		m.handleGroupInfo(groupInfoMsg{chat: m.activeChat, group: g})
		if m.info.loading || len(m.groups[m.activeChat].Members) != 40 {
			t.Fatal("group info was not applied")
		}
		for _, key := range []string{"", "end"} {
			if key == "end" {
				m.handleInfoKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnd})
			}
			view := m.View()
			if got := len(strings.Split(view, "\n")); got != h {
				t.Errorf("height %d (%s): view has %d lines", h, key, got)
			}
			for _, line := range strings.Split(view, "\n") {
				if w := ansi.StringWidth(line); w > 90 {
					t.Errorf("height %d: line %d wide", h, w)
				}
			}
		}
		if hint := ansi.Strip(m.View()); !strings.Contains(hint, "Scroll (") || !strings.Contains(hint, fmt.Sprintf(" of %d)", len(m.info.lines))) {
			t.Errorf("no scroll position in hint")
		}
	}
}
