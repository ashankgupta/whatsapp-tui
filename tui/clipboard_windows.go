//go:build windows

package tui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows clipboard through user32/kernel32, without CGO. clip.exe reads its
// stdin in the console's OEM code page, so emoji and non-Latin text arrive
// garbled; the API takes UTF-16 directly.

var (
	// System32 only, so a DLL planted next to the program is never loaded.
	clipUser32           = windows.NewLazySystemDLL("user32.dll")
	clipKernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard    = clipUser32.NewProc("OpenClipboard")
	procCloseClipboard   = clipUser32.NewProc("CloseClipboard")
	procEmptyClipboard   = clipUser32.NewProc("EmptyClipboard")
	procSetClipboardData = clipUser32.NewProc("SetClipboardData")
	procGlobalAlloc      = clipKernel32.NewProc("GlobalAlloc")
	procGlobalFree       = clipKernel32.NewProc("GlobalFree")
	procGlobalLock       = clipKernel32.NewProc("GlobalLock")
	procGlobalUnlock     = clipKernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory    = clipKernel32.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// writeNativeClipboard puts text on the Windows clipboard as CF_UNICODETEXT.
// Another program may hold the clipboard for a moment, so opening it is
// retried until ctx ends.
func writeNativeClipboard(ctx context.Context, text string) error {
	data, err := syscall.UTF16FromString(windowsClipboardText(text))
	if err != nil {
		return err
	}

	// The clipboard is opened per thread; stay on one for the whole write.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	for {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			break
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the clipboard is in use by another program")
		case <-time.After(20 * time.Millisecond):
		}
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	size := uintptr(len(data)) * unsafe.Sizeof(data[0])
	handle, _, err := procGlobalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}
	locked, _, err := procGlobalLock.Call(handle)
	if locked == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("GlobalLock: %w", err)
	}
	procRtlMoveMemory.Call(locked, uintptr(unsafe.Pointer(&data[0])), size)
	procGlobalUnlock.Call(handle)

	// On success the system owns the memory; free it only on failure.
	if r, _, err := procSetClipboardData.Call(cfUnicodeText, handle); r == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("SetClipboardData: %w", err)
	}
	return nil
}

// windowsClipboardText uses CRLF line endings, which Windows apps expect,
// and drops NULs, which would end the string early.
func windowsClipboardText(text string) string {
	text = strings.ReplaceAll(text, "\x00", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\n", "\r\n")
}
