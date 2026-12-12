//go:build !windows

package tui

import "os"

// hiddenFile is false off Windows: there, dot files are the hidden ones and
// the picker filters them by name.
func hiddenFile(os.FileInfo) bool { return false }
