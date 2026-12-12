package tui

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	bubbletea "github.com/charmbracelet/bubbletea"
	"golang.org/x/image/bmp"
)

// /paste sends what is on the clipboard: files copied in a file manager, or
// an image (a screenshot) saved to media/pasted-<time>.png. Either way the
// files go through the caption step. Reading the clipboard is per platform
// (paste_unix.go, paste_darwin.go, paste_windows.go) and never needs CGO.

var errNothingToPaste = errors.New("the clipboard has no image or copied file")

type pasteResult struct {
	paths []string
	err   error
}

func (m *Model) commandPaste() bubbletea.Cmd {
	if !m.requireChat("paste") {
		return nil
	}
	if m.isSending || m.isUploading {
		m.statusMessage = "Please wait for the current send to finish"
		return nil
	}
	m.statusMessage = "Reading the clipboard..."
	return func() bubbletea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		paths, err := readClipboardAttachment(ctx)
		return pasteResult{paths: paths, err: err}
	}
}

func (m *Model) handlePasteResult(res pasteResult) {
	if res.err != nil {
		m.statusMessage = "❌ " + res.err.Error()
		if errors.Is(res.err, errNothingToPaste) {
			m.statusMessage = "⚠️ " + res.err.Error()
		}
		return
	}
	if m.step != 1 {
		return
	}
	m.stageFiles(res.paths)
}

// savePastedImage writes an image from the clipboard as PNG in media/.
func savePastedImage(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return savePastedBytes(buf.Bytes(), ".png")
}

// savePastedBytes writes clipboard image data as-is to media/.
func savePastedBytes(data []byte, ext string) (string, error) {
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return "", err
	}
	name := "pasted-" + time.Now().Format("20060102-150405") + ext
	path, err := uniqueDownloadPath(mediaDir, name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return filepath.Abs(path)
}

// imageExtension maps a clipboard image type to a file extension.
func imageExtension(mime string) string {
	switch mime {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	}
	return ""
}

// pickImageType chooses the best image type a clipboard offers.
func pickImageType(types []string) string {
	for _, want := range []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp"} {
		for _, t := range types {
			if strings.EqualFold(strings.TrimSpace(t), want) {
				return want
			}
		}
	}
	return ""
}

// filesFromURIList reads text/uri-list (and GNOME's copied-files format,
// whose first line is "copy" or "cut"), or a pasted path, and keeps files
// that exist.
func filesFromURIList(text string) ([]string, error) {
	var paths []string
	var folders int
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || line == "copy" || line == "cut" {
			continue
		}
		path := line
		if strings.HasPrefix(line, "file://") {
			u, err := url.Parse(line)
			if err != nil {
				continue
			}
			path = u.Path
			if runtime.GOOS == "windows" {
				path = filepath.FromSlash(strings.TrimPrefix(path, "/"))
			}
		} else if !filepath.IsAbs(line) {
			continue
		}
		info, err := os.Stat(path)
		switch {
		case err != nil:
			continue
		case info.IsDir():
			folders++
		default:
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 && folders > 0 {
		return nil, fmt.Errorf("folders can't be sent; copy the files inside instead")
	}
	if len(paths) == 0 {
		return nil, errNothingToPaste
	}
	return paths, nil
}

// decodeDIB decodes a Windows device-independent bitmap (CF_DIB: a
// BITMAPINFOHEADER or later, then pixels). x/image/bmp rejects 32-bit
// BI_BITFIELDS bitmaps, which is what screenshots usually are, so 24- and
// 32-bit pixels are read here and other depths go through x/image/bmp.
func decodeDIB(data []byte) (image.Image, error) {
	if len(data) < 40 {
		return nil, fmt.Errorf("clipboard image is too short")
	}
	u32 := func(i int) uint32 { return binary.LittleEndian.Uint32(data[i:]) }
	headerSize := int(u32(0))
	width := int(int32(u32(4)))
	height := int(int32(u32(8)))
	bpp := int(binary.LittleEndian.Uint16(data[14:]))
	compression := u32(16)
	colorsUsed := int(u32(32))
	if headerSize < 40 || headerSize > len(data) || width <= 0 || height == 0 {
		return nil, fmt.Errorf("clipboard image has an unknown format")
	}
	if width > 20000 || abs(height) > 20000 {
		return nil, fmt.Errorf("clipboard image is too large")
	}

	offset := headerSize
	rMask, gMask, bMask, aMask := uint32(0xff0000), uint32(0xff00), uint32(0xff), uint32(0)
	const biRGB, biBitfields = 0, 3
	switch {
	case compression == biBitfields && headerSize == 40:
		if len(data) < 52 {
			return nil, fmt.Errorf("clipboard image is too short")
		}
		rMask, gMask, bMask = u32(40), u32(44), u32(48)
		offset += 12
	case compression == biBitfields: // V4/V5 headers carry the masks
		rMask, gMask, bMask = u32(40), u32(44), u32(48)
		if headerSize >= 56 {
			aMask = u32(52)
		}
	case compression == biRGB && bpp == 32 && headerSize >= 56:
		aMask = u32(52)
	case compression != biRGB || (bpp != 24 && bpp != 32):
		// Paletted or compressed: let x/image/bmp try with a file header.
		file := make([]byte, 14, 14+len(data))
		copy(file, "BM")
		binary.LittleEndian.PutUint32(file[2:], uint32(14+len(data)))
		pal := colorsUsed
		if pal == 0 && bpp <= 8 {
			pal = 1 << bpp
		}
		binary.LittleEndian.PutUint32(file[10:], uint32(14+headerSize+4*pal))
		return bmp.Decode(bytes.NewReader(append(file, data...)))
	}
	if compression == biRGB {
		offset += 4 * colorsUsed
	}
	if compression == biBitfields && bpp != 32 {
		return nil, fmt.Errorf("clipboard image has an unsupported format")
	}

	topDown := height < 0
	height = abs(height)
	stride := (width*bpp + 31) / 32 * 4
	if offset+stride*height > len(data) {
		return nil, fmt.Errorf("clipboard image is truncated")
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	anyAlpha := false
	for y := 0; y < height; y++ {
		row := data[offset+y*stride:]
		dy := height - 1 - y
		if topDown {
			dy = y
		}
		for x := 0; x < width; x++ {
			var c color.NRGBA
			if bpp == 24 {
				c = color.NRGBA{R: row[x*3+2], G: row[x*3+1], B: row[x*3], A: 255}
			} else {
				px := binary.LittleEndian.Uint32(row[x*4:])
				c = color.NRGBA{R: maskByte(px, rMask), G: maskByte(px, gMask), B: maskByte(px, bMask), A: 255}
				if aMask != 0 {
					c.A = maskByte(px, aMask)
					anyAlpha = anyAlpha || c.A != 0
				}
			}
			img.SetNRGBA(x, dy, c)
		}
	}
	if aMask != 0 && !anyAlpha {
		// Many programs leave the alpha byte at zero: treat it as opaque.
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img, nil
}

// maskByte extracts a channel and scales it to 8 bits.
func maskByte(px, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := 0
	for mask&1 == 0 {
		mask >>= 1
		shift++
	}
	v := (px >> shift) & mask
	if mask == 0xff {
		return uint8(v)
	}
	return uint8(v * 255 / mask)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
