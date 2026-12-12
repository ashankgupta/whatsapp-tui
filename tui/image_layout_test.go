package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"whatsapp-tui/history"
)

func writeTestPNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	path := filepath.Join(t.TempDir(), "p.png")
	f, _ := os.Create(path)
	defer f.Close()
	png.Encode(f, img)
	return path
}

func imageChat(t *testing.T, n int) *Model {
	m := syntheticModel(160, 40, 1)
	m.sixels, m.sixelNextID, m.imagePreviewErrs = map[int]*sixelImage{}, new(int), map[string]string{}
	path := writeTestPNG(t, 300, 600) // portrait, like phone photos
	m.chatMessages = nil
	for i := 0; i < n; i++ {
		m.chatMessages = append(m.chatMessages, history.Message{ChatJID: m.activeChat, WaID: fmt.Sprint("i", i),
			MediaType: "image", MediaPath: path, Text: "[image]"})
	}
	m.chatScroll = m.maxChatScroll()
	return m
}

func TestImagesTakeAtMostHalfTheChat(t *testing.T) {
	for _, mode := range []graphicsMode{graphicsBlocks, graphicsSixel} {
		saved := graphics
		graphics.mode, graphics.cellW, graphics.cellH = mode, 10, 21
		m := imageChat(t, 5)
		budget := m.chatLineBudget()
		if h := m.messageHeight(4); h > budget/2+4 {
			t.Errorf("mode %d: image bubble is %d rows of %d", mode, h, budget)
		}
		if m.chatScroll > 3 {
			t.Errorf("mode %d: only %d image(s) fit", mode, len(m.chatMessages)-m.chatScroll)
		}
		graphics = saved
	}
}

func TestWallpaperKeepsSixelRows(t *testing.T) {
	saved := graphics
	defer func() { graphics = saved }()
	graphics.mode, graphics.cellW, graphics.cellH = graphicsSixel, 10, 21
	// Scrolled into a run of images: the top rows of the body are image
	// rows with no date chip above them.
	m := imageChat(t, 5)
	lines, _ := m.visibleChatLines()
	if !sixelMarkerRe.MatchString(lines[0]) {
		t.Fatalf("test setup: the view should start inside an image")
	}
	body := strings.Split(m.renderChatMessages(), "\n")
	if !sixelMarkerRe.MatchString(body[0]) {
		t.Fatal("the wallpaper painted over the image rows")
	}
	view := m.View()
	if !strings.Contains(view, "\x1bP") { // the Sixel data itself
		t.Error("no Sixel image placed")
	}
}
