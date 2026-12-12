//go:build !windows && !darwin

package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// readClipboardAttachment uses wl-paste on Wayland and xclip on X11.
// Copied files win over images; a copied path counts as a file.
func readClipboardAttachment(ctx context.Context) ([]string, error) {
	var list func() ([]string, error)
	var read func(typ string) ([]byte, error)
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "" && hasTool("wl-paste"):
		list = func() ([]string, error) { return lines(exec.CommandContext(ctx, "wl-paste", "--list-types").Output()) }
		read = func(typ string) ([]byte, error) {
			return exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", typ).Output()
		}
	case os.Getenv("DISPLAY") != "" && hasTool("xclip"):
		list = func() ([]string, error) {
			return lines(exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", "TARGETS", "-o").Output())
		}
		read = func(typ string) ([]byte, error) {
			return exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", typ, "-o").Output()
		}
	default:
		return nil, fmt.Errorf("/paste needs wl-clipboard (Wayland) or xclip (X11)")
	}

	types, err := list()
	if err != nil {
		return nil, errNothingToPaste
	}
	for _, t := range []string{"text/uri-list", "x-special/gnome-copied-files"} {
		if hasType(types, t) {
			if data, err := read(t); err == nil {
				if paths, err := filesFromURIList(string(data)); err == nil || !errors.Is(err, errNothingToPaste) {
					return paths, err
				}
			}
		}
	}
	if typ := pickImageType(types); typ != "" {
		data, err := read(typ)
		if err != nil || len(data) == 0 {
			return nil, fmt.Errorf("could not read the image from the clipboard")
		}
		path, err := savePastedBytes(data, imageExtension(typ))
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}
	for _, t := range []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"} {
		if hasType(types, t) {
			if data, err := read(t); err == nil {
				return filesFromURIList(string(data))
			}
		}
	}
	return nil, errNothingToPaste
}

func hasTool(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func lines(out []byte, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n"), nil
}

func hasType(types []string, want string) bool {
	for _, t := range types {
		if strings.EqualFold(strings.TrimSpace(t), want) {
			return true
		}
	}
	return false
}
