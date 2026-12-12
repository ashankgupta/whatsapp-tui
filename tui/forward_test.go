package tui

import (
	"strings"
	"testing"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func keyRunes(s string) bubbletea.KeyMsg {
	return bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune(s)}
}

func TestForwardChooser(t *testing.T) {
	for _, h := range []int{14, 30} {
		m := syntheticModel(100, h, 1)
		m.startForward(1)
		if m.forward == nil {
			t.Fatalf("chooser did not open: %q", m.statusMessage)
		}
		all := m.forwardCandidates()
		if len(all) < 3 {
			t.Fatalf("candidates = %v", all)
		}
		view := m.View()
		if got := len(strings.Split(view, "\n")); got != h {
			t.Errorf("height %d: view has %d lines", h, got)
		}
		if !strings.Contains(ansi.Strip(view), "Forward") {
			t.Error("no Forward title")
		}

		// Search narrows the list; Space marks; the limit is enforced.
		target := all[1]
		for _, r := range strings.ToLower(m.chatName(target))[:4] {
			m.handleForwardKey(keyRunes(string(r)))
		}
		if list := m.forwardCandidates(); len(list) == 0 || list[0] != target {
			t.Errorf("search did not find %s: %v", target, list)
		}
		m.handleForwardKey(bubbletea.KeyMsg{Type: bubbletea.KeySpace})
		if !m.forward.isMarked(target) {
			t.Error("Space did not mark the chat")
		}
		m.forward.marked = []string{"1", "2", "3", "4", "5"}
		if m.forward.toggle("6") {
			t.Error("marked a sixth chat")
		}
		m.handleForwardKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
		if m.forward != nil {
			t.Error("Esc did not close the chooser")
		}
	}
}

func TestForwardRefusesDeletedAndMissingFiles(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.chatMessages[0].Text = history.DeletedText
	m.startForward(0)
	if m.forward != nil || !strings.Contains(m.statusMessage, "Deleted") {
		t.Errorf("deleted: %q", m.statusMessage)
	}
	m.chatMessages[1].MediaType, m.chatMessages[1].MediaPath = "document", "/nonexistent/x.pdf"
	m.startForward(1)
	if m.forward != nil || !strings.Contains(m.statusMessage, "isn't on this device") {
		t.Errorf("missing file: %q", m.statusMessage)
	}
}

func TestForwardableMediaMarksForwardedAndDropsQuote(t *testing.T) {
	raw := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		URL: proto.String("https://mmg/x"), Caption: proto.String("look"),
		ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("quoted")},
	}}
	out := forwardableMedia(raw)
	img := out.GetImageMessage()
	if img.GetURL() != "https://mmg/x" || img.GetCaption() != "look" {
		t.Errorf("media fields lost: %v", img)
	}
	if !img.GetContextInfo().GetIsForwarded() || img.GetContextInfo().GetStanzaID() != "" {
		t.Errorf("context = %v", img.GetContextInfo())
	}
	if raw.GetImageMessage().GetContextInfo().GetStanzaID() != "quoted" {
		t.Error("the original message was modified")
	}
	if forwardableMedia(&waE2E.Message{Conversation: proto.String("hi")}) != nil {
		t.Error("text is not media")
	}
}

func TestForwardResultSavesIntoOpenChat(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	n := len(m.chatMessages)
	m.handleForwardResult(forwardResult{
		sent: []history.Message{{ChatJID: m.activeChat, FromMe: true, Text: "fwd", Forwarded: true, WaID: "f1"}},
		errs: []string{"Bo: not connected"},
	})
	if len(m.chatMessages) != n+1 || !m.chatMessages[n].Forwarded {
		t.Fatal("forwarded copy not shown")
	}
	if !strings.HasPrefix(m.statusMessage, "⚠️ Forwarded to Avery Stone, but not to Bo") {
		t.Errorf("status = %q", m.statusMessage)
	}
	m.statusMessage = "" // the status also says Forwarded; look at the bubble only
	if !strings.Contains(ansi.Strip(m.View()), "↪ Forwarded") {
		t.Error("bubble does not say Forwarded")
	}
}
