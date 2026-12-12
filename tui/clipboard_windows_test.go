//go:build windows

package tui

import (
	"context"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readNativeClipboard reads CF_UNICODETEXT back, to check what was written.
func readNativeClipboard(t *testing.T) string {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	getData := clipUser32.NewProc("GetClipboardData")
	if r, _, err := procOpenClipboard.Call(0); r == 0 {
		t.Skipf("no clipboard available here: %v", err)
	}
	defer procCloseClipboard.Call()
	handle, _, err := getData.Call(cfUnicodeText)
	if handle == 0 {
		t.Fatalf("GetClipboardData: %v", err)
	}
	locked, _, _ := procGlobalLock.Call(handle)
	defer procGlobalUnlock.Call(handle)
	n, _, _ := clipKernel32.NewProc("lstrlenW").Call(locked)
	buf := make([]uint16, n+1)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), locked, uintptr(n)*2)
	return windows.UTF16ToString(buf)
}

func TestWindowsClipboardKeepsUnicode(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	text := "Hi 😂🔥 नमस्ते — “quoted” café\nsecond line"
	if err := writeNativeClipboard(ctx, text); err != nil {
		t.Skipf("no clipboard available here: %v", err)
	}
	if got, want := readNativeClipboard(t), "Hi 😂🔥 नमस्ते — “quoted” café\r\nsecond line"; got != want {
		t.Errorf("clipboard = %q, want %q", got, want)
	}
}
