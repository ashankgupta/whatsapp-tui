package tui

import (
	"strings"
	"testing"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Every command the parser knows has help, and the help lists no others.
func TestEveryCommandHasHelp(t *testing.T) {
	documented := map[string]bool{}
	for _, d := range commandDocs {
		if documented[d.name] {
			t.Errorf("/%s is documented twice", d.name)
		}
		documented[d.name] = true
		if d.desc == "" || d.group == "" {
			t.Errorf("/%s has no description or group", d.name)
		}
	}
	for _, name := range commandNames {
		if !documented[strings.TrimPrefix(name, "/")] {
			t.Errorf("%s has no help entry", name)
		}
		delete(documented, strings.TrimPrefix(name, "/"))
	}
	for name := range documented {
		t.Errorf("/%s is documented but not a command", name)
	}
}

func TestHelpCardOnEveryScreen(t *testing.T) {
	for _, step := range []int{0, 1, 3} {
		for _, size := range [][2]int{{60, 18}, {100, 34}, {180, 50}} {
			m := syntheticModel(size[0], size[1], step)
			m.runCommand("/help")
			if m.help == nil {
				t.Fatalf("step %d: /help did not open the card", step)
			}
			view := m.View()
			lines := strings.Split(view, "\n")
			if len(lines) != size[1] {
				t.Errorf("step %d %v: %d lines", step, size, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Errorf("step %d %v: line %d is %d wide", step, size, i, w)
				}
			}
			if !strings.Contains(ansi.Strip(view), "Commands") || !strings.Contains(ansi.Strip(view), "/act") {
				t.Errorf("step %d %v: card content missing", step, size)
			}
		}
	}
}

func TestHelpFilterAndRun(t *testing.T) {
	m := syntheticModel(100, 34, 1)
	m.runCommand("/help")
	for _, r := range "gallery" {
		m.handleHelpKey(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune{r}})
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "/media") || strings.Contains(view, "/voice") {
		t.Error("filter by description did not find /media alone")
	}
	// Enter on a command that needs words puts it in the composer.
	m.help.query = "find"
	m.handleHelpKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter})
	if m.help != nil || m.messageLines[0] != "/find " {
		t.Errorf("Enter on /find: help=%v composer=%q", m.help != nil, m.messageLines[0])
	}
	// Enter on a command without words runs it.
	m.runCommand("/help")
	m.help.query = "starred"
	m.handleHelpKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter})
	if !strings.Contains(m.statusMessage, "starred") {
		t.Errorf("/starred did not run: %q", m.statusMessage)
	}
	// Chat commands explain themselves elsewhere instead of failing silently.
	m = syntheticModel(100, 34, 3)
	m.runCommand("/help")
	m.help.query = "media"
	if view := ansi.Strip(m.View()); !strings.Contains(view, "· in a chat") {
		t.Error("unavailable command not marked")
	}
	m.handleHelpKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter})
	if m.statusMessage != "⚠️ /media works in a chat" {
		t.Errorf("status = %q", m.statusMessage)
	}
	// Esc clears the search first, then closes; F1 opens it anywhere.
	m.runCommand("/help")
	m.help.query = "x"
	m.handleHelpKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	m.handleHelpKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if m.help != nil {
		t.Error("Esc twice did not close")
	}
	m.Update(bubbletea.KeyMsg{Type: bubbletea.KeyF1})
	if m.help == nil {
		t.Error("F1 did not open help")
	}
}

func TestSlashSuggestions(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.messageLines = []string{"/fi"}
	list := m.slashCandidates()
	if len(list) < 2 || list[0].name != "find" || list[1].name != "file" {
		t.Fatalf("suggestions = %v", list)
	}
	view := m.View()
	if !strings.Contains(ansi.Strip(view), "Send files: browse") || len(strings.Split(view, "\n")) != 30 {
		t.Error("overlay missing or the view changed height")
	}
	// ↓ then Tab completes the second; Enter on a partial runs the choice.
	m.handleSlashKey(bubbletea.KeyMsg{Type: bubbletea.KeyDown})
	m.handleSlashKey(bubbletea.KeyMsg{Type: bubbletea.KeyTab})
	if m.messageLines[0] != "/file " || len(m.slashCandidates()) != 0 {
		t.Errorf("Tab: composer = %q", m.messageLines[0])
	}
	m.messageLines = []string{"/star"}
	m.Update(bubbletea.KeyMsg{Type: bubbletea.KeyEnter})
	if !strings.Contains(m.statusMessage, "starred") {
		t.Errorf("Enter on /star: %q", m.statusMessage)
	}
	// Not for messages: "//", text with spaces, or Esc-hidden.
	for _, text := range []string{"//fi", "/fi le", "hello"} {
		m.messageLines = []string{text}
		if len(m.slashCandidates()) != 0 {
			t.Errorf("%q showed suggestions", text)
		}
	}
	m.messageLines = []string{"/p"}
	m.handleSlashKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if len(m.slashCandidates()) != 0 {
		t.Error("Esc did not hide suggestions")
	}
	// A short query matches names only, not every description.
	if got := matchCommands("m"); len(got) > 6 {
		t.Errorf("/m matched %d commands", len(got))
	}
}
