package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

func TestEmojiDataLoads(t *testing.T) {
	seen := map[string]bool{}
	for i, tab := range emojiTabs {
		if i > 0 && len(tab.items) == 0 {
			t.Errorf("tab %s is empty", tab.title)
		}
		if w := lipgloss.Width(tab.icon); w != 2 {
			t.Errorf("tab icon %s is %d wide", tab.icon, w)
		}
		for _, e := range tab.items {
			if seen[e.char] {
				t.Errorf("duplicate %s (%s)", e.char, e.name)
			}
			seen[e.char] = true
			if strings.Contains(e.name, "skin tone") || e.name == "" {
				t.Errorf("bad entry %q %q", e.char, e.name)
			}
		}
	}
	if len(emojiAll) < 1500 {
		t.Errorf("only %d emoji loaded", len(emojiAll))
	}
	for _, char := range defaultRecentEmoji {
		if emojiNames[char] == "" {
			t.Errorf("default recent %s has no name", char)
		}
	}
}

// TestEmojiDataCRLF guards against a Windows checkout rewriting the embedded
// table's line endings (core.autocrlf), which used to leave every tab empty.
func TestEmojiDataCRLF(t *testing.T) {
	crlf := strings.ReplaceAll(strings.ReplaceAll(emojiData, "\r\n", "\n"), "\n", "\r\n")
	tabs := parseEmojiTabs(crlf)
	if len(tabs) != len(emojiTabs) {
		t.Fatalf("tabs = %d, want %d", len(tabs), len(emojiTabs))
	}
	for i, tab := range tabs {
		if i > 0 && len(tab.items) == 0 {
			t.Errorf("tab %s is empty with CRLF data", tab.title)
		}
		if len(tab.items) != len(emojiTabs[i].items) {
			t.Errorf("tab %s has %d items, want %d", tab.title, len(tab.items), len(emojiTabs[i].items))
		}
		for _, e := range tab.items {
			if strings.ContainsAny(e.name, "\r\n") {
				t.Fatalf("bad name %q", e.name)
			}
		}
	}
}

func TestSearchEmoji(t *testing.T) {
	if got := searchEmoji("thumbs up"); len(got) == 0 || got[0].char != "👍" {
		t.Errorf("thumbs up -> %v", got)
	}
	got := searchEmoji("heart")
	if len(got) < 10 {
		t.Fatalf("heart -> %d results", len(got))
	}
	found := false
	for _, e := range got {
		found = found || e.name == "red heart"
	}
	if !found {
		t.Error("heart does not find red heart")
	}
	// Names starting with the query rank before names merely containing it.
	if !strings.HasPrefix(got[0].name, "heart") {
		t.Errorf("first heart result = %q", got[0].name)
	}
	if len(searchEmoji("zzqx")) != 0 {
		t.Error("nonsense query matched")
	}
}

func emojiKey(m *Model, k bubbletea.KeyType) bubbletea.Cmd {
	return m.handleEmojiKey(bubbletea.KeyMsg{Type: k})
}

func emojiType(m *Model, s string) {
	for _, r := range s {
		if r == ' ' {
			emojiKey(m, bubbletea.KeySpace)
			continue
		}
		m.handleEmojiKey(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune{r}})
	}
}

func TestEmojiPickerInsertsIntoComposer(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.messageLines = []string{"nice "}
	m.openEmojiPicker(false)
	if m.emojiPick.tab != 0 || len(m.emojiItems()) != len(defaultRecentEmoji) {
		t.Fatalf("picker did not open on Recent")
	}
	emojiType(m, "thumbs up")
	emojiKey(m, bubbletea.KeyEnter)
	if got := m.messageLines[0]; got != "nice 👍" {
		t.Errorf("composer = %q", got)
	}
	if m.emojiPick == nil {
		t.Error("picker closed after inserting; it should stay open")
	}
	if m.recentEmoji[0] != "👍" {
		t.Errorf("recent = %v", m.recentEmoji[:3])
	}
	// Backspace with an empty search takes back the whole emoji.
	emojiKey(m, bubbletea.KeyCtrlU)
	emojiKey(m, bubbletea.KeyBackspace)
	if got := m.messageLines[0]; got != "nice " {
		t.Errorf("after backspace composer = %q", got)
	}
	emojiKey(m, bubbletea.KeyEsc)
	if m.emojiPick != nil {
		t.Error("Esc did not close the picker")
	}
}

func TestEmojiPickerNavigation(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.openEmojiPicker(false)
	emojiKey(m, bubbletea.KeyTab)
	if m.emojiPick.tab != 1 {
		t.Fatalf("Tab -> %d", m.emojiPick.tab)
	}
	cols := m.emojiCols()
	emojiKey(m, bubbletea.KeyDown)
	emojiKey(m, bubbletea.KeyRight)
	if m.emojiPick.cursor != cols+1 {
		t.Errorf("cursor = %d, want %d", m.emojiPick.cursor, cols+1)
	}
	emojiKey(m, bubbletea.KeyEnd)
	if m.emojiPick.cursor != len(m.emojiItems())-1 {
		t.Error("End did not reach the last emoji")
	}
	emojiKey(m, bubbletea.KeyShiftTab)
	emojiKey(m, bubbletea.KeyShiftTab)
	if m.emojiPick.tab != len(emojiTabs)-1 || m.emojiPick.cursor != 0 {
		t.Errorf("Shift+Tab wrap -> tab %d cursor %d", m.emojiPick.tab, m.emojiPick.cursor)
	}
}

func TestEmojiPickerReacts(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.reacting = true
	m.reactionTarget = 0
	m.update(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune{'+'}})
	if m.emojiPick == nil || !m.emojiPick.reaction {
		t.Fatal("+ did not open the reaction picker")
	}
	// Esc goes back to choosing a message, still reacting.
	emojiKey(m, bubbletea.KeyEsc)
	if m.emojiPick != nil || !m.reacting {
		t.Fatal("Esc did not return to /react")
	}
	m.openEmojiPicker(true)
	emojiType(m, "fire")
	if cmd := emojiKey(m, bubbletea.KeyEnter); cmd == nil {
		t.Error("no reaction was sent")
	}
	if m.emojiPick != nil || m.reacting || m.recentEmoji[0] != "🔥" {
		t.Errorf("after react: pick=%v reacting=%v recent=%v", m.emojiPick != nil, m.reacting, m.recentEmoji[0])
	}
}

func TestEmojiPickerMouse(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.openEmojiPicker(false)
	top := m.chatBodyTopRow()
	click := func(x, y int) {
		m.handleEmojiMouse(bubbletea.MouseMsg{X: x, Y: y, Button: bubbletea.MouseButtonLeft, Action: bubbletea.MouseActionPress})
	}
	click(1+2*emojiCellWidth+1, top) // third tab
	if m.emojiPick.tab != 2 {
		t.Fatalf("tab click -> %d", m.emojiPick.tab)
	}
	want := m.emojiItems()[m.emojiCols()+1].char
	click(1+emojiCellWidth+2, top+3) // second grid row, second cell
	if got := m.messageLines[0]; got != want {
		t.Errorf("click inserted %q, want %q", got, want)
	}
}

func TestEmojiPickerKeepsBodyBudget(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {60, 14}, {160, 48}, {50, 10}} {
		m := syntheticModel(size[0], size[1], 1)
		m.openEmojiPicker(false)
		emojiKey(m, bubbletea.KeyTab)
		for i := 0; i < 40; i++ {
			emojiKey(m, bubbletea.KeyDown)
		}
		body := strings.Split(m.renderChatMessages(), "\n")
		if len(body) != m.chatLineBudget() {
			t.Errorf("%v: picker draws %d rows, budget %d", size, len(body), m.chatLineBudget())
		}
		for _, line := range body[2 : len(body)-1] { // grid rows
			if w := lipgloss.Width(line); w > size[0]-2 {
				t.Errorf("%v: row is %d wide, leaves no slack", size, w)
			}
		}
		if got := len(strings.Split(m.View(), "\n")); got != size[1] {
			t.Errorf("%v: view has %d lines", size, got)
		}
		if sel := m.emojiItems()[m.emojiPick.cursor].char; !strings.Contains(ansi.Strip(m.renderChatMessages()), sel) {
			t.Errorf("%v: highlighted emoji scrolled out of view", size)
		}
	}
}

func TestRecentEmojiPersist(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := syntheticModel(100, 30, 1)
	m.store = store
	m.rememberEmoji("🦊")
	m.rememberEmoji("👍")
	m.rememberEmoji("🦊")

	next := syntheticModel(100, 30, 1)
	next.store = store
	next.loadRecentEmoji()
	if got := strings.Join(next.recentEmoji[:3], ""); got != "🦊👍❤️" {
		t.Errorf("reloaded recents = %q", got)
	}
}

func TestDropLastGrapheme(t *testing.T) {
	for in, want := range map[string]string{"": "", "abc": "ab", "hi ❤️": "hi ", "👩‍💻": "", "a🇮🇳": "a", "é": ""} {
		if got := dropLastGrapheme(in); got != want {
			t.Errorf("dropLastGrapheme(%q) = %q, want %q", in, got, want)
		}
	}
}

// terminalModel replays a rendered line the way a terminal with a given
// width rule would, honouring CSI n G, and returns the furthest column
// written. The rules model real terminals that disagree with lipgloss.
type terminalModel func(cluster string) int

func runeCols(r rune) int {
	switch {
	case r == 0x200D, r >= 0xFE00 && r <= 0xFE0F, r == 0x20E3, r >= 0xE0020 && r <= 0xE007F:
		return 0
	case lipgloss.Width(string(r)) == 2:
		return 2
	}
	return 1
}

var terminalModels = map[string]terminalModel{
	// wcswidth (Alacritty, older foot): parts add up, so 🐈‍⬛ is 4 and ❤️ is 1.
	"sum": func(c string) int {
		w := 0
		for _, r := range c {
			w += runeCols(r)
		}
		return w
	},
	// foot's default: clusters, at most 2 wide, and VS16 makes an emoji 2,
	// so keycaps (#️⃣), which lipgloss counts as 1, take 2.
	"foot": func(c string) int {
		if strings.ContainsRune(c, 0xFE0F) {
			return 2
		}
		w := 0
		for _, r := range c {
			w += runeCols(r)
		}
		return min(w, 2)
	},
}

func (model terminalModel) furthest(line string) int {
	col, furthest := 0, 0
	for len(line) > 0 {
		if strings.HasPrefix(line, "\x1b[") {
			end := strings.IndexFunc(line[2:], func(r rune) bool { return r >= 0x40 && r <= 0x7e })
			if end < 0 {
				break
			}
			params, final := line[2:2+end], line[2+end]
			if final == 'G' {
				n := 0
				fmt.Sscan(params, &n)
				col = max(0, n-1)
			}
			line = line[3+end:]
			continue
		}
		cluster, rest, _, _ := uniseg.FirstGraphemeClusterInString(line, -1)
		col += model(cluster)
		furthest = max(furthest, col)
		line = rest
	}
	return furthest
}

func TestEmojiPickerSurvivesTerminalWidths(t *testing.T) {
	for _, size := range [][2]int{{128, 36}, {80, 24}, {50, 14}} {
		for _, query := range []string{"ca", "family", "heart", "keycap", "flag", "camping", ""} {
			m := syntheticModel(size[0], size[1], 1)
			m.openEmojiPicker(true)
			emojiType(m, query)
			for i := 0; i < 3; i++ {
				emojiKey(m, bubbletea.KeyRight)
			}
			for name, model := range terminalModels {
				for n, line := range strings.Split(m.View(), "\n") {
					if got := model.furthest(line); got > size[0] {
						t.Errorf("%s terminal %v %q: line %d reaches column %d and would wrap: %q",
							name, size, query, n, got, ansi.Strip(line))
					}
				}
			}
		}
	}
}

// Every picker emoji must measure as wide in lipgloss as in a terminal that
// widens VS16 clusters, or inserting it would break the composer line.
func TestEmojiDataWidthsAgree(t *testing.T) {
	for _, e := range emojiAll {
		if got, foot := lipgloss.Width(e.char), terminalModels["foot"](e.char); got != foot {
			t.Errorf("%s (%s): lipgloss %d, foot %d", e.char, e.name, got, foot)
		}
	}
}
