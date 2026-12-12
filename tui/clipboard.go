package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// clipboardTool is one external program that can put text on the desktop
// clipboard. The text is always fed on stdin, so no shell quoting is needed.
type clipboardTool struct {
	name  string
	args  []string
	utf16 bool // feed UTF-16LE with a BOM (clip.exe), not UTF-8
}

// copyResult is delivered back to Update after a clipboard write.
type copyResult struct {
	err error
}

// clipboardTools lists the helpers to try, best first. Linux and the BSDs
// commonly have wl-copy on Wayland and xclip or xsel on X11; the others use
// the platform's own command.
func clipboardTools() []clipboardTool {
	switch runtime.GOOS {
	case "darwin":
		return []clipboardTool{{name: "pbcopy"}}
	case "windows":
		// Fallback only: writeNativeClipboard is tried first. clip.exe
		// garbles UTF-8 but reads UTF-16LE with a BOM correctly.
		return []clipboardTool{{name: "clip.exe", utf16: true}}
	default:
		var tools []clipboardTool
		if os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland" {
			tools = append(tools, clipboardTool{name: "wl-copy"})
		}
		return append(tools,
			clipboardTool{name: "xclip", args: []string{"-selection", "clipboard"}},
			clipboardTool{name: "xsel", args: []string{"--clipboard", "--input"}},
		)
	}
}

// copyMessageCmd writes one message body to the desktop clipboard off the UI
// goroutine. Clipboard helpers are opportunistic: the first installed one
// that succeeds wins, and the error from the last attempt is reported.
func copyMessageCmd(text string) bubbletea.Cmd {
	return func() bubbletea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return copyResult{err: copyTextToClipboard(ctx, text)}
	}
}

func copyTextToClipboard(ctx context.Context, text string) error {
	native := writeNativeClipboard(ctx, text)
	if native == nil {
		return nil
	}
	err := copyTextWith(ctx, text, clipboardTools(), exec.LookPath, runClipboardTool)
	if err != nil && runtime.GOOS == "windows" {
		return fmt.Errorf("%v; %v", native, err)
	}
	return err
}

// copyTextWith is the testable core of copyTextToClipboard. lookPath decides
// which helpers exist; run writes the text through one of them.
func copyTextWith(
	ctx context.Context,
	text string,
	tools []clipboardTool,
	lookPath func(string) (string, error),
	run func(context.Context, string, []string, string) (string, error),
) error {
	var failures []string
	for _, tool := range tools {
		path, err := lookPath(tool.name)
		if err != nil {
			continue
		}
		input := text
		if tool.utf16 {
			input = utf16LEWithBOM(text)
		}
		out, err := run(ctx, path, tool.args, input)
		if err == nil {
			return nil
		}
		detail := strings.Join(strings.Fields(strings.TrimSpace(out)), " ")
		if detail == "" {
			detail = strings.Join(strings.Fields(err.Error()), " ")
		}
		failures = append(failures, tool.name+": "+detail)
	}
	if len(failures) == 0 {
		return fmt.Errorf("no clipboard helper found (%s)", clipboardInstallHint())
	}
	return fmt.Errorf("%s", strings.Join(failures, "; "))
}

func runClipboardTool(ctx context.Context, path string, args []string, text string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// clipboardInstallHint names what would make copying work on this system.
func clipboardInstallHint() string {
	switch runtime.GOOS {
	case "windows":
		return "clip.exe is missing from System32"
	case "darwin":
		return "pbcopy is missing"
	default:
		return "install wl-clipboard, xclip or xsel"
	}
}

// utf16LEWithBOM encodes text the way clip.exe recognises as Unicode, with
// CRLF line endings for Windows apps.
func utf16LEWithBOM(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	units := utf16.Encode([]rune(text))
	b := make([]byte, 2, 2+2*len(units))
	b[0], b[1] = 0xFF, 0xFE
	for _, u := range units {
		b = append(b, byte(u), byte(u>>8))
	}
	return string(b)
}
