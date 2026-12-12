//go:build !windows

package tui

import (
	"context"
	"errors"
)

var errNoNativeClipboard = errors.New("no native clipboard")

// writeNativeClipboard is Windows-only; elsewhere the helpers in
// clipboardTools are used.
func writeNativeClipboard(context.Context, string) error {
	return errNoNativeClipboard
}
