package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// pickerTree makes dir/{Docs/,photos/,.hidden,b.txt,A.pdf,notes-b.md}.
func pickerTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"Docs", "photos"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{".hidden", "b.txt", "A.pdf", "notes-b.md", filepath.Join("Docs", "inner.txt")} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func names(rows []pickEntry) string {
	out := make([]string, len(rows))
	for i, e := range rows {
		out[i] = e.name
	}
	return strings.Join(out, ",")
}

func TestReadPickDirSortsFoldersFirst(t *testing.T) {
	dir := pickerTree(t)
	entries, err := readPickDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Folders first, then files, case-insensitively by name.
	if got, want := names(entries), "Docs,photos,.hidden,A.pdf,b.txt,notes-b.md"; got != want {
		t.Errorf("order = %s, want %s", got, want)
	}
}

func TestPickerVisibleFilters(t *testing.T) {
	dir := pickerTree(t)
	entries, _ := readPickDir(dir)
	p := &filePicker{dir: dir, entries: entries}

	if got := names(p.visible("")); got != "..,Docs,photos,A.pdf,b.txt,notes-b.md" {
		t.Errorf("no filter: %s", got)
	}
	// Prefix matches first, then matches inside the name.
	if got := names(p.visible("B")); got != "b.txt,notes-b.md" {
		t.Errorf("filter b: %s", got)
	}
	if got := names(p.visible(".h")); got != ".hidden" {
		t.Errorf("dot filter shows hidden files: %s", got)
	}
	root := &filePicker{dir: string(filepath.Separator)}
	if got := names(root.visible("")); got != "" {
		t.Errorf("root has a parent row: %s", got)
	}
}

func TestLooksLikePath(t *testing.T) {
	for in, want := range map[string]bool{
		"report":             false,
		"my file.pdf":        false,
		"~":                  true,
		"..":                 true,
		"~/Downloads/a.pdf":  true,
		"/tmp/a":             true,
		"Docs/inner.txt":     true,
		"'/tmp/quoted file'": true,
		"file:///tmp/a.png":  true,
	} {
		if got := looksLikePath(in); got != want {
			t.Errorf("looksLikePath(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 940: "940 B", 1536: "1.5 KB", 12 << 10: "12 KB", 3500000: "3.3 MB"} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func pickerModel(t *testing.T, dir string) *Model {
	t.Helper()
	m := syntheticModel(100, 30, 1)
	cmd := m.openFilePicker(dir)
	m.handlePickDir(cmd().(pickDirMsg))
	return m
}

func typeKeys(m *Model, s string) {
	for _, r := range s {
		m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune{r}})
	}
}

// runPickerCmd delivers a folder listing command back to the model.
func runPickerCmd(t *testing.T, m *Model, cmd bubbletea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	msg, ok := cmd().(pickDirMsg)
	if !ok {
		t.Fatalf("expected a folder listing, got %T", cmd())
	}
	m.handlePickDir(msg)
}

func TestPickerNavigation(t *testing.T) {
	dir := pickerTree(t)
	m := pickerModel(t, dir)

	// Typing filters; Enter on a folder opens it and clears the filter.
	typeKeys(m, "doc")
	runPickerCmd(t, m, m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter}))
	if m.filePick.dir != filepath.Join(dir, "Docs") || m.attachInput != "" {
		t.Fatalf("Enter did not open Docs: dir=%s filter=%q", m.filePick.dir, m.attachInput)
	}
	// Backspace on an empty filter goes up and keeps Docs selected.
	runPickerCmd(t, m, m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyBackspace}))
	if m.filePick.dir != dir {
		t.Fatalf("Backspace did not go up: %s", m.filePick.dir)
	}
	if e := m.filePick.visible("")[m.filePick.cursor]; e.name != "Docs" {
		t.Errorf("selection after going up = %s, want Docs", e.name)
	}
	// A typed relative path is resolved against the picker folder.
	typeKeys(m, "Docs/")
	runPickerCmd(t, m, m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter}))
	if m.filePick.dir != filepath.Join(dir, "Docs") {
		t.Errorf("typed folder path not opened: %s", m.filePick.dir)
	}
	// Esc closes and remembers the folder.
	m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyEsc})
	if m.attaching || m.filePick != nil || m.lastPickDir != filepath.Join(dir, "Docs") {
		t.Errorf("Esc: attaching=%v pick=%v last=%s", m.attaching, m.filePick != nil, m.lastPickDir)
	}
}

func TestPickerNoMatchDoesNotSend(t *testing.T) {
	m := pickerModel(t, pickerTree(t))
	typeKeys(m, "zzz")
	if cmd := m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyEnter}); cmd != nil || m.isUploading {
		t.Error("Enter with no match started something")
	}
	if !m.attaching {
		t.Error("picker closed on a miss")
	}
}

func TestPickerKeepsBodyBudget(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 80; i++ {
		_ = os.WriteFile(filepath.Join(dir, strings.Repeat("x", i%40)+string(rune('a'+i%26))+".txt"), nil, 0o644)
	}
	for _, size := range [][2]int{{100, 30}, {60, 14}, {160, 48}} {
		m := syntheticModel(size[0], size[1], 1)
		m.handlePickDir(m.openFilePicker(dir)().(pickDirMsg))
		for i := 0; i < 50; i++ {
			m.handlePickerKey(bubbletea.KeyMsg{Type: bubbletea.KeyDown})
		}
		body := strings.Split(m.renderChatMessages(), "\n")
		if len(body) != m.chatLineBudget() {
			t.Errorf("%v: picker draws %d rows, budget %d", size, len(body), m.chatLineBudget())
		}
		for _, line := range body {
			if w := lipgloss.Width(line); w > size[0] {
				t.Errorf("%v: row is %d wide: %q", size, w, ansi.Strip(line))
			}
		}
		view := strings.Split(m.View(), "\n")
		if len(view) != size[1] {
			t.Errorf("%v: view has %d lines, want %d", size, len(view), size[1])
		}
		if !strings.Contains(ansi.Strip(m.View()), "Type to filter") {
			t.Errorf("%v: filter input not visible", size)
		}
		selected := m.filePick.visible("")[m.filePick.cursor].name
		marked := ""
		for _, line := range strings.Split(ansi.Strip(m.renderChatMessages()), "\n") {
			if strings.HasPrefix(line, "▌") {
				marked = line
			}
		}
		if !strings.Contains(marked, selected) {
			t.Errorf("%v: selected row %q scrolled out of view", size, selected)
		}
	}
}
