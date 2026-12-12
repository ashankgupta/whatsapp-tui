package tui

import (
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestParseSlashCommand(t *testing.T) {
	tests := []struct {
		raw   string
		name  string
		args  string
		found bool
	}{
		{raw: "/help", name: "help", found: true},
		{raw: "  /file   ./notes.pdf ", name: "file", args: "./notes.pdf", found: true},
		{raw: "/later tomorrow 8am send the note", name: "later", args: "tomorrow 8am send the note", found: true},
		{raw: "/schedule", name: "later", found: true},
		{raw: "//help", found: false},
		{raw: "hello /help", found: false},
		{raw: "/unknown", found: false},
	}
	for _, tt := range tests {
		name, args, found := parseSlashCommand(tt.raw)
		if name != tt.name || args != tt.args || found != tt.found {
			t.Errorf("parseSlashCommand(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tt.raw, name, args, found, tt.name, tt.args, tt.found)
		}
	}
}

func TestSlashCommandsOpenPickers(t *testing.T) {
	m := syntheticModel(120, 36, 1)
	m.messageLines = []string{"/act"}
	if _, handled := m.runCommand(m.commandText()); !handled {
		t.Fatal("/act was not handled")
	}
	if !m.acting {
		t.Fatal("/act did not open the message picker")
	}
	if m.messageLines[0] != "" {
		t.Fatal("/act left text in the composer")
	}

	m = syntheticModel(120, 36, 1)
	m.messageLines = []string{"/later", "tomorrow 9am", "Send the note"}
	if _, handled := m.runCommand(m.commandText()); !handled {
		t.Fatal("/later was not handled")
	}
	if !m.whenPrompt {
		t.Fatal("/later did not open the time prompt")
	}
	if strings.Join(m.messageLines, "\n") != "tomorrow 9am\nSend the note" {
		t.Fatalf("/later did not carry the message forward: %q", m.messageLines)
	}
}

func TestSelectionViewHighlightsEveryPickerTarget(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	modes := []struct {
		name  string
		setup func(*Model, int)
	}{
		{name: "react", setup: func(m *Model, target int) { m.reacting = true; m.reactionTarget = target }},
		{name: "act", setup: func(m *Model, target int) { m.acting = true; m.reactionTarget = target }},
		{name: "save", setup: func(m *Model, target int) { m.savingMedia = true; m.saveTarget = target }},
		{name: "play", setup: func(m *Model, target int) { m.choosingAudio = true; m.audioTarget = target }},
	}
	for _, mode := range modes {
		m := syntheticModel(120, 36, 1)
		target := 1
		mode.setup(m, target)
		if got := m.selectionTarget(); got != target {
			t.Errorf("%s: selection target = %d, want %d", mode.name, got, target)
		}
		view := m.View()
		if !strings.Contains(view, "\x1b[38;2;0;168;131m") {
			t.Errorf("%s: highlighted message has no accent border", mode.name)
		}
		if !strings.Contains(view, "Got it. I’ll bring the rollout note.") {
			t.Errorf("%s: selected message is not in view", mode.name)
		}
	}
}

func TestCommandHintsReplaceCtrlActions(t *testing.T) {
	m := syntheticModel(120, 36, 0)
	row := m.renderAddContactRow()
	if !strings.Contains(row, "/new") || strings.Contains(row, "^N") {
		t.Errorf("new-contact row still advertises a Ctrl action: %q", row)
	}
	if sub := m.subtitle("12025550199"); !strings.Contains(sub, "/name") || strings.Contains(sub, "^E") {
		t.Errorf("unsaved-contact subtitle still advertises a Ctrl action: %q", sub)
	}

	m = syntheticModel(120, 36, 1)
	m.chatScheduled = []history.Scheduled{{
		ID: 3, ChatJID: m.activeChat, Text: "Send the summary",
		SendAt: time.Now().AddDate(0, 0, 1), Status: history.ScheduledPending,
	}}
	banner := m.renderScheduledBanner()
	if !strings.Contains(banner, "/later") || strings.Contains(banner, "^L") {
		t.Errorf("scheduled banner still advertises a Ctrl action: %q", banner)
	}

	m.handleScheduledSent([]ScheduledResult{{Missed: true}})
	if !strings.Contains(m.statusMessage, "/later") || strings.Contains(m.statusMessage, "^L") {
		t.Errorf("missed status still advertises a Ctrl action: %q", m.statusMessage)
	}
}

func TestSelectedListRowUsesSelectionSurface(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	m := syntheticModel(120, 36, 0)
	row := m.renderListRow("Avery Stone", "14:20", "The draft is ready", 0, true)
	const selectedBG = "\x1b[48;2;42;56;65m"
	if !strings.Contains(row, selectedBG) {
		t.Fatalf("selected row does not paint the selection surface: %q", row)
	}

	bubble := m.renderMessageBubble(m.chatMessages[0], true, true, true)
	const selectionTeal = "\x1b[38;2;47;197;165m"
	if !strings.Contains(bubble, selectionTeal) {
		t.Fatalf("selected bubble does not use the bright selection teal: %q", bubble)
	}

	cell := scheduledTimeCell(history.Scheduled{Status: history.ScheduledPending, SendAt: time.Now().Add(time.Hour)}, time.Now(), true)
	const selectedDetail = "\x1b[38;2;174;186;193m"
	if !strings.Contains(cell, selectedDetail) {
		t.Fatalf("selected scheduled detail is not AA-safe: %q", cell)
	}
}
