//go:build windows

package tui

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWindowsPickerPaths(t *testing.T) {
	if !looksLikePath("D:") || !looksLikePath(`C:\Users`) {
		t.Error("drive paths are treated as filters")
	}
	for in, want := range map[string]string{
		"D:":                         `D:\`,
		`"C:\Users\me\a b.pdf"`:      `C:\Users\me\a b.pdf`,
		"file:///C:/Users/me/a.pdf":  `C:\Users\me\a.pdf`,
		"file:///C:/My%20Docs/a.pdf": `C:\My Docs\a.pdf`,
	} {
		if got, err := expandLocalPath(in, `C:\base`); err != nil || got != want {
			t.Errorf("expandLocalPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	home, _ := os.UserHomeDir()
	if got, _ := expandLocalPath(`~\Downloads`, ""); got != filepath.Join(home, "Downloads") {
		t.Errorf(`~\Downloads = %q`, got)
	}
}

func TestWindowsHiddenAttributeFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"desktop.ini", "visible.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := syscall.UTF16PtrFromString(filepath.Join(dir, "desktop.ini"))
	if err := syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM); err != nil {
		t.Fatal(err)
	}
	entries, err := readPickDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(entries); got != "visible.txt" {
		t.Errorf("listing = %s, want visible.txt only", got)
	}
}
