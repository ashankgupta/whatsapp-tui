package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// galleryModel opens /media on a chat with 10 photos, 1 video with only a
// thumbnail in its message, 2 documents and 1 voice note.
func galleryModel(t *testing.T, width, height int) *Model {
	t.Helper()
	t.Chdir(t.TempDir())
	store, err := history.Open("h.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	m := syntheticModel(width, height, 1)
	m.sixels, m.sixelNextID, m.imagePreviewErrs = map[int]*sixelImage{}, new(int), map[string]string{}
	m.store = store
	photo := writeTestPNG(t, 200, 150)
	thumb, _ := os.ReadFile(photo) // any decodable image works as a "JPEG" thumbnail
	raw, _ := proto.Marshal(&waE2E.Message{VideoMessage: &waE2E.VideoMessage{JPEGThumbnail: thumb}})
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	add := func(i int, msg history.Message) {
		msg.ChatJID, msg.WaID, msg.Timestamp = m.activeChat, fmt.Sprint("g", i), at.Add(time.Duration(i)*time.Minute)
		store.Save(msg)
	}
	for i := 0; i < 10; i++ {
		add(i, history.Message{MediaType: "image", MediaPath: photo, Text: "[image]"})
	}
	add(10, history.Message{MediaType: "video", MediaRaw: raw, Text: "[video]"})
	add(11, history.Message{MediaType: "document", MediaName: "plan.pdf", Text: "[file] plan.pdf"})
	add(12, history.Message{MediaType: "document", MediaName: "notes.txt", Text: "[file] notes.txt", FromMe: true})
	add(13, history.Message{MediaType: "audio", Text: "Voice message 0:07"})
	add(14, history.Message{Text: "plain text is not media"})
	m.chatMessages, _ = store.Messages(m.activeChat, 500)
	m.chatScroll = m.maxChatScroll()

	cmd := m.commandMedia()
	if m.gallery == nil {
		t.Fatalf("gallery did not open: %q", m.statusMessage)
	}
	if cmd == nil {
		t.Fatal("no thumbnail command for the video")
	}
	m.handleGalleryThumbs(cmd().(galleryThumbsMsg))
	return m
}

func TestGalleryTabsAndOrder(t *testing.T) {
	m := galleryModel(t, 120, 36)
	g := m.gallery
	if len(g.items[galleryMedia]) != 11 || len(g.items[galleryDocs]) != 2 || len(g.items[galleryAudio]) != 1 {
		t.Fatalf("tabs = %d/%d/%d", len(g.items[galleryMedia]), len(g.items[galleryDocs]), len(g.items[galleryAudio]))
	}
	if g.items[galleryMedia][0].WaID != "g10" {
		t.Errorf("newest first: got %s", g.items[galleryMedia][0].WaID)
	}
	if g.thumbs["g10"] == "" || !fileExists(g.thumbs["g10"]) {
		t.Error("video thumbnail was not written from the message")
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Media 11") || !strings.Contains(view, "Docs 2") || !strings.Contains(view, "▶ 1 Dec") {
		t.Error("tabs or video label missing")
	}
	m.handleGalleryKey(bubbletea.KeyMsg{Type: bubbletea.KeyTab})
	view = ansi.Strip(m.View())
	if g.tab != galleryDocs || !strings.Contains(view, "notes.txt") || !strings.Contains(view, "You · 1 Dec") {
		t.Error("Docs tab not shown")
	}
}

func TestGalleryGridNavigation(t *testing.T) {
	m := galleryModel(t, 120, 36)
	cols := m.galleryCols()
	if cols < 3 {
		t.Fatalf("cols = %d", cols)
	}
	key := func(k bubbletea.KeyType) { m.handleGalleryKey(bubbletea.KeyMsg{Type: k}) }
	key(bubbletea.KeyRight)
	key(bubbletea.KeyDown)
	if got := m.gallery.cursor[galleryMedia]; got != 1+cols {
		t.Errorf("right+down = %d, want %d", got, 1+cols)
	}
	key(bubbletea.KeyEnd)
	key(bubbletea.KeyDown) // already last: stays
	if got := m.gallery.cursor[galleryMedia]; got != 10 {
		t.Errorf("end = %d", got)
	}
	// Scrolled so the selection is visible.
	if row := 10 / cols; row < m.gallery.scroll[galleryMedia] || row >= m.gallery.scroll[galleryMedia]+m.galleryPageRows() {
		t.Errorf("selection row %d not visible (scroll %d, page %d)", row, m.gallery.scroll[galleryMedia], m.galleryPageRows())
	}
}

func TestGalleryKeepsBudget(t *testing.T) {
	saved := graphics
	defer func() { graphics = saved }()
	for _, mode := range []graphicsMode{graphicsBlocks, graphicsSixel} {
		graphics.mode, graphics.cellW, graphics.cellH = mode, 10, 21
		for _, size := range [][2]int{{60, 16}, {100, 30}, {200, 50}} {
			m := galleryModel(t, size[0], size[1])
			for _, tab := range []int{galleryMedia, galleryDocs} {
				m.gallery.tab = tab
				view := m.View()
				if got := len(strings.Split(view, "\n")); got != size[1] {
					t.Errorf("mode %d %v tab %d: %d lines", mode, size, tab, got)
				}
				for i, line := range strings.Split(m.renderChatMessages(), "\n") {
					if w := ansi.StringWidth(line); w > size[0] {
						t.Errorf("mode %d %v tab %d: row %d is %d wide", mode, size, tab, i, w)
					}
				}
			}
		}
	}
}

func TestGalleryClickSelectsThenOpens(t *testing.T) {
	m := galleryModel(t, 120, 36)
	top := m.chatBodyTopRow() + galleryChrome
	x := 1 + (galleryTileCols+galleryTileGap)*2 + 3 // third tile
	click := bubbletea.MouseMsg{X: x, Y: top + 2, Button: bubbletea.MouseButtonLeft, Action: bubbletea.MouseActionPress}
	m.handleGalleryMouse(click)
	if m.gallery.cursor[galleryMedia] != 2 {
		t.Fatalf("click selected %d", m.gallery.cursor[galleryMedia])
	}
	if cmd := m.handleGalleryMouse(click); cmd == nil || !m.isSavingMedia || !m.openAfterSave {
		t.Error("second click did not open")
	}
	// Clicking a tab switches to it.
	m.isSavingMedia = false
	labels := m.galleryTabLabels()
	m.handleGalleryMouse(bubbletea.MouseMsg{X: 1 + len([]rune(labels[0])) + 2, Y: m.chatBodyTopRow(),
		Button: bubbletea.MouseButtonLeft, Action: bubbletea.MouseActionPress})
	if m.gallery.tab != galleryDocs {
		t.Errorf("tab click went to %d", m.gallery.tab)
	}
}

func TestGalleryDownloadAndShowInChat(t *testing.T) {
	m := galleryModel(t, 120, 36)
	m.handleGalleryKey(bubbletea.KeyMsg{Type: bubbletea.KeyRight}) // a photo with a file
	if cmd := m.handleGalleryKey(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune("d")}); cmd == nil || m.openAfterSave {
		t.Error("d did not start a plain download")
	}
	if m.gallery == nil {
		t.Fatal("the gallery closed on download")
	}
	m.isSavingMedia = false
	m.gallery.tab = galleryMedia
	m.gallery.cursor[galleryMedia] = 0 // the video: no file and no client
	if cmd := m.galleryFetch(true); cmd != nil || !strings.Contains(m.statusMessage, "no longer available") {
		t.Errorf("unavailable video: %q", m.statusMessage)
	}
	m.handleGalleryKey(bubbletea.KeyMsg{Type: bubbletea.KeyRunes, Runes: []rune("g")})
	if m.gallery != nil || m.chatMessages[m.chatScroll].WaID == "" {
		t.Fatal("g did not return to the chat")
	}
	found := false
	for i := m.chatScroll; i < len(m.chatMessages); i++ {
		found = found || m.chatMessages[i].WaID == "g10"
	}
	if !found {
		t.Error("the video message is not in view")
	}
}

func TestGalleryEmptyChat(t *testing.T) {
	t.Chdir(t.TempDir())
	store, _ := history.Open(filepath.Join(t.TempDir(), "h.db"))
	defer store.Close()
	m := syntheticModel(100, 30, 1)
	m.store = store
	if m.commandMedia(); m.gallery != nil || !strings.Contains(m.statusMessage, "No photos") {
		t.Errorf("empty: %q", m.statusMessage)
	}
}
