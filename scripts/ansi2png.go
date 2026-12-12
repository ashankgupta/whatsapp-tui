//go:build ignore

// ansi2png renders a captured ANSI transcript into a PNG, used to produce
// the screenshots in assets/ from the fixtures written by
// `go test -tags capture ./tui -run TestWriteSyntheticCaptures`:
//
//	go run scripts/ansi2png.go tui/testdata/captures/desktop.txt assets/chat.png 9 18
package main

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	regularFont = "/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Regular.ttf"
	boldFont    = "/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Bold.ttf"
)

type cell struct {
	glyph rune
	fg    color.RGBA
	bg    color.RGBA
	bold  bool
}

var (
	defaultFG = color.RGBA{0xe9, 0xed, 0xef, 0xff}
	defaultBG = color.RGBA{0x0b, 0x14, 0x1a, 0xff}
)

func parseColor(params []string, i int) (color.RGBA, int) {
	if i+4 > len(params) || params[i] != "2" {
		return defaultFG, i
	}
	r, _ := strconv.Atoi(params[i+1])
	g, _ := strconv.Atoi(params[i+2])
	b, _ := strconv.Atoi(params[i+3])
	return color.RGBA{uint8(r), uint8(g), uint8(b), 0xff}, i + 4
}

func applySGR(state *cell, seq string) {
	body := strings.TrimSuffix(seq, "m")
	if strings.HasPrefix(body, "?") {
		return
	}
	params := strings.Split(body, ";")
	if len(params) == 1 && params[0] == "" {
		*state = cell{fg: defaultFG, bg: defaultBG}
		return
	}
	for i := 0; i < len(params); i++ {
		code, _ := strconv.Atoi(params[i])
		switch code {
		case 0:
			*state = cell{fg: defaultFG, bg: defaultBG}
		case 1:
			state.bold = true
		case 22:
			state.bold = false
		case 38:
			fg, next := parseColor(params, i+1)
			state.fg, i = fg, next
		case 48:
			bg, next := parseColor(params, i+1)
			state.bg, i = bg, next
		case 39:
			state.fg = defaultFG
		case 49:
			state.bg = defaultBG
		}
	}
}

func parseLine(line string) []cell {
	state := cell{fg: defaultFG, bg: defaultBG}
	cells := []cell{}
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == 0x1b && i+1 < len(runes) && runes[i+1] == '[' {
			start := i + 2
			for i+1 < len(runes) && !((runes[i+1] >= 'A' && runes[i+1] <= 'Z') || (runes[i+1] >= 'a' && runes[i+1] <= 'z')) {
				i++
			}
			if i+1 < len(runes) {
				seq := string(runes[start : i+2])
				if strings.HasSuffix(seq, "m") {
					applySGR(&state, seq)
				}
				i++
			}
			continue
		}
		if r == '\r' || r == '\n' {
			continue
		}
		c := state
		c.glyph = r
		cells = append(cells, c)
		if lipgloss.Width(string(r)) > 1 {
			blank := state
			blank.glyph = 0
			cells = append(cells, blank)
		}
	}
	return cells
}

func loadFace(path string, size float64) font.Face {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	f, err := opentype.Parse(data)
	if err != nil {
		panic(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	return face
}

func main() {
	if len(os.Args) < 5 {
		fmt.Fprintln(os.Stderr, "usage: ansi2png <in.txt> <out.png> <cellW> <cellH>")
		os.Exit(2)
	}
	input, output := os.Args[1], os.Args[2]
	cellW, _ := strconv.Atoi(os.Args[3])
	cellH, _ := strconv.Atoi(os.Args[4])
	if cellW < 4 || cellH < 6 {
		cellW, cellH = 9, 18
	}

	file, err := os.Open(input)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}

	cols := 0
	for _, line := range lines {
		if n := len(parseLine(line)); n > cols {
			cols = n
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, cols*cellW, len(lines)*cellH))
	draw.Draw(img, img.Bounds(), image.NewUniform(defaultBG), image.Point{}, draw.Src)

	regular := loadFace(regularFont, float64(cellH-3))
	bold := loadFace(boldFont, float64(cellH-3))
	ascent := regular.Metrics().Ascent.Ceil()

	for row, line := range lines {
		for col, c := range parseLine(line) {
			x, y := col*cellW, row*cellH
			draw.Draw(img, image.Rect(x, y, x+cellW, y+cellH), image.NewUniform(c.bg), image.Point{}, draw.Src)
			if c.glyph == 0 || c.glyph == ' ' {
				continue
			}
			face := regular
			if c.bold {
				face = bold
			}
			d := font.Drawer{Dst: img, Src: image.NewUniform(c.fg), Face: face, Dot: fixed.P(x+1, y+ascent)}
			d.DrawString(string(c.glyph))
		}
	}

	out, err := os.Create(output)
	if err != nil {
		panic(err)
	}
	defer out.Close()
	if err := png.Encode(out, img); err != nil {
		panic(err)
	}
}
