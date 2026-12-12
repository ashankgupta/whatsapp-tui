package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSystemdUnits(t *testing.T) {
	service, timer := systemdUnits(`/opt/my apps/whatsapp-tui`, `/home/me/100% chats`)
	for _, want := range []string{
		`ExecStart="/opt/my apps/whatsapp-tui" schedule run`,
		`WorkingDirectory=/home/me/100%% chats`,
		"Type=oneshot",
	} {
		if !strings.Contains(service, want) {
			t.Errorf("service lacks %q:\n%s", want, service)
		}
	}
	if !strings.Contains(timer, "OnCalendar=*-*-* *:*:00") || !strings.Contains(timer, "WantedBy=timers.target") {
		t.Errorf("timer:\n%s", timer)
	}
}

func TestCronLines(t *testing.T) {
	line := cronLine("/usr/bin/whatsapp-tui", "/home/me/wa")
	if !strings.HasPrefix(line, "* * * * * cd '/home/me/wa' && '/usr/bin/whatsapp-tui' schedule run") || !strings.HasSuffix(line, cronMarker) {
		t.Fatalf("cron line: %s", line)
	}
	table := "MAILTO=me\n0 3 * * * backup\n" + line + "\n"
	if got := withoutCronLines(table); got != "MAILTO=me\n0 3 * * * backup" {
		t.Fatalf("withoutCronLines: %q", got)
	}
}

func TestLaunchdPlist(t *testing.T) {
	plist := launchdPlist("/Applications/A & B/whatsapp-tui", "/Users/me/wa")
	for _, want := range []string{"<string>/Applications/A &amp; B/whatsapp-tui</string>", "<integer>60</integer>", "<string>" + launchdLabel + "</string>"} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q", want)
		}
	}
}

func TestWindowsLauncher(t *testing.T) {
	script := windowsLauncherScript(`C:\Program Files\wa\whatsapp-tui.exe`, `C:\Users\me\wa`)
	for _, want := range []string{
		`shell.CurrentDirectory = "C:\Users\me\wa"`,
		`shell.Run """C:\Program Files\wa\whatsapp-tui.exe"" schedule run", 0, True`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("launcher lacks %q:\n%s", want, script)
		}
	}
}

func TestTakeLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lock")
	unlock, err := takeLock(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := takeLock(path, time.Minute); err == nil {
		t.Fatal("second lock should fail")
	}
	unlock()
	if _, err := takeLock(path, time.Minute); err != nil {
		t.Fatal("lock after unlock:", err)
	}
	// A lock left behind by a crashed run is taken over once stale.
	old := time.Now().Add(-time.Hour)
	os.Chtimes(path, old, old)
	if _, err := takeLock(path, time.Minute); err != nil {
		t.Fatal("stale lock:", err)
	}
}

func TestAbsFromStart(t *testing.T) {
	saved := startDir
	defer func() { startDir = saved }()
	startDir = filepath.FromSlash("/home/me/projects")
	if got, _ := absFromStart("notes.txt"); got != filepath.FromSlash("/home/me/projects/notes.txt") {
		t.Errorf("relative: %s", got)
	}
	abs := filepath.Join(t.TempDir(), "x.pdf")
	if got, _ := absFromStart(abs); got != abs {
		t.Errorf("absolute: %s", got)
	}
}

func TestParseAt(t *testing.T) {
	req, err := parseSendArgs([]string{"Mom", "--at", "tomorrow 9:00", "Happy", "birthday"}, emptyInput(t))
	if err != nil || req.At != "tomorrow 9:00" || req.Text != "Happy birthday" || req.To != "Mom" {
		t.Fatalf("got %+v, %v", req, err)
	}
	req, err = parseSendArgs([]string{"--at=in 2h", "me", "stretch"}, emptyInput(t))
	if err != nil || req.At != "in 2h" || req.To != "me" {
		t.Fatalf("--at=: got %+v, %v", req, err)
	}
	if _, err := parseSendArgs([]string{"me", "hi", "--at"}, emptyInput(t)); err == nil {
		t.Fatal("--at without a value should fail")
	}
}
