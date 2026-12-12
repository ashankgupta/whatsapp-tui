package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCopyTextFallsBackToNextTool(t *testing.T) {
	type call struct {
		path string
		args []string
		text string
	}
	var calls []call

	err := copyTextWith(
		context.Background(),
		"hello\nworld",
		[]clipboardTool{
			{name: "missing"},
			{name: "first"},
			{name: "second", args: []string{"--clip"}},
		},
		func(name string) (string, error) {
			if name == "missing" {
				return "", errors.New("not found")
			}
			return "/bin/" + name, nil
		},
		func(_ context.Context, path string, args []string, text string) (string, error) {
			calls = append(calls, call{path: path, args: args, text: text})
			if path == "/bin/first" {
				return "no display\n", errors.New("exit 1")
			}
			return "", nil
		},
	)
	if err != nil {
		t.Fatalf("copyTextWith returned %v, want success", err)
	}
	if len(calls) != 2 {
		t.Fatalf("tried %d tools, want 2: %+v", len(calls), calls)
	}
	if calls[0].path != "/bin/first" || calls[1].path != "/bin/second" {
		t.Fatalf("wrong tool order: %+v", calls)
	}
	if calls[1].args[0] != "--clip" {
		t.Fatalf("second tool args = %q, want --clip", calls[1].args)
	}
	if calls[1].text != "hello\nworld" {
		t.Fatalf("text = %q, want the message body", calls[1].text)
	}
}

func TestCopyTextReportsFailuresAndMissingTools(t *testing.T) {
	err := copyTextWith(
		context.Background(), "hello",
		[]clipboardTool{{name: "broken"}},
		func(string) (string, error) { return "/bin/broken", nil },
		func(context.Context, string, []string, string) (string, error) {
			return "cannot open clipboard\n", errors.New("exit 1")
		},
	)
	if err == nil || !strings.Contains(err.Error(), "broken: cannot open clipboard") {
		t.Fatalf("failure error = %v", err)
	}

	err = copyTextWith(
		context.Background(), "hello",
		[]clipboardTool{{name: "missing"}},
		func(string) (string, error) { return "", errors.New("not found") },
		func(context.Context, string, []string, string) (string, error) {
			t.Fatal("ran a tool that was not installed")
			return "", nil
		},
	)
	if err == nil || !strings.Contains(err.Error(), "no clipboard helper found") {
		t.Fatalf("missing-tool error = %v", err)
	}
}

func TestClipboardToolsAreAvailablePerPlatform(t *testing.T) {
	tools := clipboardTools()
	if len(tools) == 0 {
		t.Fatal("no clipboard tools configured")
	}
	for _, tool := range tools {
		if tool.name == "" {
			t.Fatalf("clipboard tool has no name: %+v", tools)
		}
	}
}

func TestUTF16FallbackForClipExe(t *testing.T) {
	got := utf16LEWithBOM("é😂\nx")
	want := "\xff\xfe" + "\xe9\x00" + "\x3d\xd8\x02\xde" + "\x0d\x00\x0a\x00" + "x\x00"
	if got != want {
		t.Errorf("utf16LEWithBOM = % x, want % x", got, want)
	}
	var fed string
	err := copyTextWith(context.Background(), "é",
		[]clipboardTool{{name: "clip.exe", utf16: true}},
		func(name string) (string, error) { return name, nil },
		func(_ context.Context, _ string, _ []string, input string) (string, error) {
			fed = input
			return "", nil
		})
	if err != nil || fed != "\xff\xfe\xe9\x00" {
		t.Errorf("clip.exe fed % x, err %v", fed, err)
	}
}
