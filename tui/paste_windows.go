//go:build windows

package tui

import (
	"context"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pasteShell32          = windows.NewLazySystemDLL("shell32.dll")
	procDragQueryFileW    = pasteShell32.NewProc("DragQueryFileW")
	procIsFormatAvailable = clipUser32.NewProc("IsClipboardFormatAvailable")
	procGetClipboardData  = clipUser32.NewProc("GetClipboardData")
	procGlobalSize        = clipKernel32.NewProc("GlobalSize")
)

const (
	cfDIB   = 8
	cfHDROP = 15
)

// readClipboardAttachment reads copied files (CF_HDROP) or a bitmap
// (CF_DIB, saved as PNG) straight from the Windows clipboard.
func readClipboardAttachment(ctx context.Context) ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("the clipboard is busy; try again")
		case <-time.After(20 * time.Millisecond):
		}
	}
	paths, dib, err := readClipboardLocked()
	procCloseClipboard.Call()
	if err != nil || paths != nil {
		return paths, err
	}
	img, err := decodeDIB(dib)
	if err != nil {
		return nil, err
	}
	path, err := savePastedImage(img)
	if err != nil {
		return nil, err
	}
	return []string{path}, nil
}

// readClipboardLocked runs with the clipboard open. It returns files, or a
// copy of the DIB bytes (decoded after the clipboard is closed).
func readClipboardLocked() ([]string, []byte, error) {
	if r, _, _ := procIsFormatAvailable.Call(cfHDROP); r != 0 {
		h, _, _ := procGetClipboardData.Call(cfHDROP)
		if h == 0 {
			return nil, nil, errNothingToPaste
		}
		count, _, _ := procDragQueryFileW.Call(h, 0xFFFFFFFF, 0, 0)
		var list string
		for i := uintptr(0); i < count; i++ {
			n, _, _ := procDragQueryFileW.Call(h, i, 0, 0)
			buf := make([]uint16, n+1)
			procDragQueryFileW.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), n+1)
			list += windows.UTF16ToString(buf) + "\n"
		}
		paths, err := filesFromURIList(list)
		return paths, nil, err
	}
	if r, _, _ := procIsFormatAvailable.Call(cfDIB); r == 0 {
		return nil, nil, errNothingToPaste
	}
	h, _, _ := procGetClipboardData.Call(cfDIB)
	if h == 0 {
		return nil, nil, errNothingToPaste
	}
	size, _, _ := procGlobalSize.Call(h)
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 || size == 0 {
		return nil, nil, errNothingToPaste
	}
	defer procGlobalUnlock.Call(h)
	data := make([]byte, size)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
	return nil, data, nil
}
