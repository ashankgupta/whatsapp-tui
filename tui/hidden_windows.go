//go:build windows

package tui

import (
	"os"
	"syscall"
)

// hiddenFile reports whether Windows marks a file hidden or system, the
// files Explorer hides by default (desktop.ini, NTUSER.DAT, $Recycle.Bin).
func hiddenFile(info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false
	}
	return data.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}
