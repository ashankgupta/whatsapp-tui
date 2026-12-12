package main

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// emptyInput is an empty, non-terminal standard input.
func emptyInput(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestParseSendArgs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(file, []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}

	req, err := parseSendArgs([]string{"Rahul", "running", "late"}, emptyInput(t))
	if err != nil || req.To != "Rahul" || req.Text != "running late" || req.File != "" {
		t.Fatalf("text: got %+v, %v", req, err)
	}

	req, err = parseSendArgs([]string{"me", "--file", file, "monthly", "report"}, emptyInput(t))
	if err != nil || req.To != "me" || req.File != file || req.Caption != "monthly report" || req.Text != "" {
		t.Fatalf("file: got %+v, %v", req, err)
	}

	req, err = parseSendArgs([]string{"-f", file, "Family"}, emptyInput(t))
	if err != nil || req.To != "Family" || req.File != file {
		t.Fatalf("file first: got %+v, %v", req, err)
	}

	if _, err := parseSendArgs([]string{"--help"}, emptyInput(t)); !errors.Is(err, errHelp) {
		t.Fatalf("help: got %v", err)
	}
	if _, err := parseSendArgs(nil, emptyInput(t)); err == nil {
		t.Fatal("no recipient: expected an error")
	}
	if _, err := parseSendArgs([]string{"me"}, emptyInput(t)); err == nil {
		t.Fatal("empty message from empty input: expected an error")
	}
	if _, err := parseSendArgs([]string{"me", "--file", dir}, emptyInput(t)); err == nil {
		t.Fatal("folder as file: expected an error")
	}
	if _, err := parseSendArgs([]string{"me", "--file"}, emptyInput(t)); err == nil {
		t.Fatal("missing file path: expected an error")
	}

	// Message from piped input.
	in := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(in, []byte("tests passed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	req, err = parseSendArgs([]string{"me"}, f)
	if err != nil || req.Text != "tests passed" {
		t.Fatalf("stdin: got %+v, %v", req, err)
	}
}

func TestOpenLaunchArgs(t *testing.T) {
	args := openLaunchArgs("/opt/whatsapp-tui", "/home/user/chats", "1203630000000000@g.us")
	want := []string{"/opt/whatsapp-tui", "--dir", "/home/user/chats", "--open", "1203630000000000@g.us"}
	if len(args) != len(want) {
		t.Fatalf("got %q, want %q", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("got %q, want %q", args, want)
		}
	}

	// The data folder and chat stay separate arguments even with spaces.
	args = openLaunchArgs("/opt/bin/app", "/home/me/My Chats", "A B")
	if args[2] != "/home/me/My Chats" || args[4] != "A B" {
		t.Fatalf("arguments were joined: %q", args)
	}
}

func TestIsWhatsAppWindow(t *testing.T) {
	for _, tc := range []struct {
		class, title string
		want         bool
	}{
		{"org.omarchy.whatsapp-tui", "zsh", true},
		{"Alacritty", "whatsapp-tui", true},
		{"Alacritty", "whatsapp-tui — chat", false},
		{"code", "cli_open.go — whatsapp-tui — VS Code", false},
		{"firefox", "whatsapp-tui on GitHub", false},
	} {
		if got := isWhatsAppWindow(tc.class, tc.title); got != tc.want {
			t.Errorf("%q / %q: got %v, want %v", tc.class, tc.title, got, tc.want)
		}
	}
}

func TestAskAppOpenChat(t *testing.T) {
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	listener, err := net.Listen("unix", controlSocket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	const chat = "1203630000000000@g.us"
	got := make(chan sendRequest, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var req sendRequest
		if err := json.NewDecoder(conn).Decode(&req); err != nil {
			return
		}
		got <- req
		_ = json.NewEncoder(conn).Encode(sendResponse{OK: true})
	}()

	resp, handled := askApp(sendRequest{Action: actionOpenChat, To: chat}, time.Second)
	if !handled || !resp.OK {
		t.Fatalf("app did not answer: %+v, %v", resp, handled)
	}
	select {
	case req := <-got:
		if req.Action != actionOpenChat || req.To != chat {
			t.Fatalf("unexpected request: %+v", req)
		}
	case <-time.After(time.Second):
		t.Fatal("the app never received the request")
	}
}

func TestTakeStartupOpen(t *testing.T) {
	args, chat, err := takeStartupOpen([]string{"--dir", "/data", "--open", "12025550199"})
	if err != nil || chat != "12025550199" || len(args) != 2 || args[0] != "--dir" {
		t.Fatalf("long form: got %q, %q, %v", args, chat, err)
	}
	args, chat, err = takeStartupOpen([]string{"-o", "me"})
	if err != nil || chat != "me" || len(args) != 0 {
		t.Fatalf("short form: got %q, %q, %v", args, chat, err)
	}
	if _, _, err := takeStartupOpen([]string{"--open"}); err == nil {
		t.Fatal("missing chat: expected an error")
	}
	// The `open` subcommand's chat is positional and must be left alone.
	args, chat, err = takeStartupOpen([]string{"open", "me"})
	if err != nil || chat != "" || len(args) != 2 {
		t.Fatalf("subcommand: got %q, %q, %v", args, chat, err)
	}
}
