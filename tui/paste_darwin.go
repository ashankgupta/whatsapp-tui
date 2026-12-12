//go:build darwin

package tui

import (
	"context"
	"encoding/hex"
	"os/exec"
	"strings"
)

// readClipboardAttachment asks AppleScript for a copied file first, then
// for PNG image data (which it prints as «data PNGf…hex…»).
func readClipboardAttachment(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "osascript", "-e",
		`set out to ""
try
	repeat with f in (the clipboard as «class furl» as list)
		set out to out & POSIX path of f & linefeed
	end repeat
end try
return out`).Output()
	if err == nil && strings.TrimSpace(string(out)) != "" {
		if paths, err := filesFromURIList(string(out)); err == nil {
			return paths, nil
		}
	}
	out, err = exec.CommandContext(ctx, "osascript", "-e", "the clipboard as «class PNGf»").Output()
	if err != nil {
		return nil, errNothingToPaste
	}
	text := strings.TrimSpace(string(out))
	text = strings.TrimPrefix(text, "«data PNGf")
	text = strings.TrimSuffix(text, "»")
	data, err := hex.DecodeString(text)
	if err != nil || len(data) == 0 {
		return nil, errNothingToPaste
	}
	path, err := savePastedBytes(data, ".png")
	if err != nil {
		return nil, err
	}
	return []string{path}, nil
}
