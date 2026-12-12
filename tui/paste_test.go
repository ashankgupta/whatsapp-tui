package tui

import (
	"encoding/binary"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dib builds a 2×2 CF_DIB: red, green / blue, white, top row first in the
// picture (bottom-up in memory unless topDown).
func dib(bpp int, bitfields, topDown bool) []byte {
	header := make([]byte, 40)
	binary.LittleEndian.PutUint32(header[0:], 40)
	binary.LittleEndian.PutUint32(header[4:], 2)
	h := int32(2)
	if topDown {
		h = -2
	}
	binary.LittleEndian.PutUint32(header[8:], uint32(h))
	binary.LittleEndian.PutUint16(header[12:], 1)
	binary.LittleEndian.PutUint16(header[14:], uint16(bpp))
	if bitfields {
		binary.LittleEndian.PutUint32(header[16:], 3)
		masks := make([]byte, 12)
		binary.LittleEndian.PutUint32(masks[0:], 0xff0000)
		binary.LittleEndian.PutUint32(masks[4:], 0xff00)
		binary.LittleEndian.PutUint32(masks[8:], 0xff)
		header = append(header, masks...)
	}
	px := func(r, g, b byte) []byte {
		if bpp == 24 {
			return []byte{b, g, r}
		}
		return []byte{b, g, r, 0} // alpha left at zero, as many apps do
	}
	top := append(px(255, 0, 0), px(0, 255, 0)...)
	bottom := append(px(0, 0, 255), px(255, 255, 255)...)
	pad := func(row []byte) []byte {
		for len(row)%4 != 0 {
			row = append(row, 0)
		}
		return row
	}
	rows := [][]byte{pad(bottom), pad(top)}
	if topDown {
		rows = [][]byte{pad(top), pad(bottom)}
	}
	return append(append(header, rows[0]...), rows[1]...)
}

func TestDecodeDIB(t *testing.T) {
	for _, c := range []struct {
		name               string
		bpp                int
		bitfields, topDown bool
	}{{"24-bit", 24, false, false}, {"32-bit", 32, false, false}, {"32-bit bitfields", 32, true, false}, {"top-down", 32, true, true}} {
		img, err := decodeDIB(dib(c.bpp, c.bitfields, c.topDown))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		want := map[[2]int]color.NRGBA{{0, 0}: {255, 0, 0, 255}, {1, 0}: {0, 255, 0, 255}, {0, 1}: {0, 0, 255, 255}, {1, 1}: {255, 255, 255, 255}}
		for at, w := range want {
			if got := color.NRGBAModel.Convert(img.At(at[0], at[1])).(color.NRGBA); got != w {
				t.Errorf("%s: pixel %v = %v, want %v", c.name, at, got, w)
			}
		}
	}
	if _, err := decodeDIB([]byte("short")); err == nil {
		t.Error("short data decoded")
	}
	truncated := dib(32, true, false)
	if _, err := decodeDIB(truncated[:len(truncated)-4]); err == nil {
		t.Error("truncated data decoded")
	}
}

func TestFilesFromURIList(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "my report.pdf")
	os.WriteFile(file, []byte("x"), 0o644)
	slash := filepath.ToSlash(file)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash // file:///C:/… on Windows
	}
	uri := "file://" + slash
	uri = strings.ReplaceAll(uri, " ", "%20")
	for _, in := range []string{uri + "\r\n", "copy\n" + uri, "# comment\n" + uri + "\nfile:///nope", file} {
		got, err := filesFromURIList(in)
		if err != nil || len(got) != 1 || got[0] != file {
			t.Errorf("filesFromURIList(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := filesFromURIList("file://" + strings.TrimSuffix(slash, "/my report.pdf")); err == nil || !strings.Contains(err.Error(), "folders") {
		t.Errorf("folder error = %v", err)
	}
	if _, err := filesFromURIList("just some text"); err != errNothingToPaste {
		t.Errorf("text error = %v", err)
	}
}

func TestPickImageType(t *testing.T) {
	if got := pickImageType([]string{"TARGETS", "image/jpeg", "image/png"}); got != "image/png" {
		t.Errorf("got %q", got)
	}
	if pickImageType([]string{"text/plain"}) != "" {
		t.Error("text counted as an image")
	}
}
