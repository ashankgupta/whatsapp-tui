//go:build windows

package tui

import (
	"context"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// putClipboard puts raw bytes on the clipboard in the given format.
func putClipboard(t *testing.T, format uintptr, data []byte) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, err := procOpenClipboard.Call(0); r == 0 {
		t.Skipf("no clipboard available here: %v", err)
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	h, _, _ := procGlobalAlloc.Call(0x0002, uintptr(len(data))) // GMEM_MOVEABLE
	p, _, _ := procGlobalLock.Call(h)
	procRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(format, h); r == 0 {
		t.Fatalf("SetClipboardData: %v", err)
	}
}

func TestWindowsPasteBitmap(t *testing.T) {
	t.Chdir(t.TempDir())
	putClipboard(t, cfDIB, dib(32, true, false))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	paths, err := readClipboardAttachment(ctx)
	if err != nil || len(paths) != 1 {
		t.Fatalf("paste = %v, %v", paths, err)
	}
	f, err := os.Open(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 2 {
		t.Fatalf("saved image: %v, %v", img, err)
	}
}

func TestWindowsPasteCopiedFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b ü.pdf")
	os.WriteFile(a, []byte("a"), 0o644)
	os.WriteFile(b, []byte("b"), 0o644)
	// DROPFILES: pFiles, pt.x, pt.y, fNC, fWide; then NUL-separated UTF-16 paths.
	data := make([]byte, 20)
	binary.LittleEndian.PutUint32(data[0:], 20)
	binary.LittleEndian.PutUint32(data[16:], 1)
	for _, p := range []string{a, b} {
		u, _ := windows.UTF16FromString(p)
		for _, c := range u {
			data = binary.LittleEndian.AppendUint16(data, c)
		}
	}
	data = binary.LittleEndian.AppendUint16(data, 0)
	putClipboard(t, cfHDROP, data)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	paths, err := readClipboardAttachment(ctx)
	if err != nil || len(paths) != 2 || paths[0] != a || paths[1] != b {
		t.Fatalf("paste = %q, %v", paths, err)
	}
}
