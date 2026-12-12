package main

// `whatsapp-tui schedule install|uninstall`: a background timer that runs
// `whatsapp-tui schedule run` every minute, so scheduled messages go out
// while the app is closed. It uses what each system provides: a systemd
// user timer (or cron) on Linux, launchd on macOS, Task Scheduler on
// Windows. The data folder gets a marker file (tui.TimerMarker) naming the
// method, so the app and `schedule` know it's on.

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"whatsapp-tui/tui"
)

const (
	timerName       = "whatsapp-tui-schedule"
	launchdLabel    = "com.whatsapp-tui.schedule"
	windowsTask     = "whatsapp-tui schedule"
	cronMarker      = "# whatsapp-tui schedule"
	windowsLauncher = "schedule-run.vbs"

	methodSystemd = "systemd timer"
	methodCron    = "cron"
	methodLaunchd = "launchd"
	methodWindows = "Task Scheduler"
)

// timerMethod is how background sending was set up, or "" if it isn't.
func timerMethod() string {
	data, err := os.ReadFile(tui.TimerMarker)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func timerFileExists() bool { return timerMethod() != "" }

// timerInstall sets up the background timer for the current data folder.
func timerInstall() int {
	if _, err := os.Stat("session.db"); err != nil {
		fmt.Fprintln(os.Stderr, "❌ no session.db here: log in with the app first, and run this in its folder (or use --dir)")
		return 1
	}
	data, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌", err)
		return 1
	}
	exe, err := executablePath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not find this program's location:", err)
		return 1
	}

	var method string
	switch runtime.GOOS {
	case "linux":
		if systemdAvailable() {
			method, err = methodSystemd, installSystemd(exe, data)
		} else {
			method, err = methodCron, installCron(exe, data)
		}
	case "darwin":
		method, err = methodLaunchd, installLaunchd(exe, data)
	case "windows":
		method, err = methodWindows, installWindowsTask(exe, data)
	default:
		method, err = methodCron, installCron(exe, data)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not set up background sending:", err)
		return 1
	}
	if err := os.WriteFile(tui.TimerMarker, []byte(method+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "❌", err)
		return 1
	}

	fmt.Printf("✅ Scheduled messages are now sent even while the app is closed (%s, checks every minute).\n", method)
	switch method {
	case methodSystemd:
		fmt.Println("The computer has to be on and you logged in.")
	default:
		fmt.Println("The computer has to be on.")
	}
	fmt.Println("If you move the program or this folder, run 'whatsapp-tui schedule install' again.")
	fmt.Println("To turn it off: whatsapp-tui schedule uninstall")
	return 0
}

// timerUninstall removes the background timer.
func timerUninstall() int {
	method := timerMethod()
	var err error
	switch {
	case method == methodSystemd || (method == "" && runtime.GOOS == "linux" && systemdAvailable()):
		err = uninstallSystemd()
		if method == "" {
			_ = uninstallCron()
		}
	case method == methodCron || (method == "" && runtime.GOOS != "darwin" && runtime.GOOS != "windows"):
		err = uninstallCron()
	case method == methodLaunchd || (method == "" && runtime.GOOS == "darwin"):
		err = uninstallLaunchd()
	case method == methodWindows || (method == "" && runtime.GOOS == "windows"):
		err = uninstallWindowsTask()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "❌ could not remove background sending:", err)
		return 1
	}
	_ = os.Remove(tui.TimerMarker)
	_ = os.Remove(windowsLauncher)
	fmt.Println("✅ Background sending is off. Scheduled messages now go out only while the app is open.")
	return 0
}

// run executes a helper command and includes its output in errors.
func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	hideConsole(cmd)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(out.String()); msg != "" {
			return fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), msg)
		}
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// --- Linux: systemd user timer ---

func systemdAvailable() bool {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	return run("systemctl", "--user", "show-environment") == nil
}

func systemdDir() string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(homeDir(), ".config")
	}
	return filepath.Join(config, "systemd", "user")
}

// systemdUnits returns the service and timer files.
func systemdUnits(exe, data string) (service, timer string) {
	service = fmt.Sprintf(`[Unit]
Description=Send scheduled WhatsApp messages (whatsapp-tui)

[Service]
Type=oneshot
WorkingDirectory=%s
ExecStart=%s schedule run
`, systemdEscape(data), systemdQuote(exe))
	timer = `[Unit]
Description=Check for scheduled WhatsApp messages every minute (whatsapp-tui)

[Timer]
OnCalendar=*-*-* *:*:00
AccuracySec=5s
Persistent=true

[Install]
WantedBy=timers.target
`
	return service, timer
}

// systemdEscape protects % (systemd specifiers) in a path.
func systemdEscape(s string) string { return strings.ReplaceAll(s, "%", "%%") }

// systemdQuote quotes a path for ExecStart.
func systemdQuote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(systemdEscape(s))
	return `"` + s + `"`
}

func installSystemd(exe, data string) error {
	dir := systemdDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	service, timer := systemdUnits(exe, data)
	if err := os.WriteFile(filepath.Join(dir, timerName+".service"), []byte(service), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, timerName+".timer"), []byte(timer), 0o644); err != nil {
		return err
	}
	if err := run("systemctl", "--user", "daemon-reload"); err != nil {
		return err
	}
	return run("systemctl", "--user", "enable", "--now", timerName+".timer")
}

func uninstallSystemd() error {
	_ = run("systemctl", "--user", "disable", "--now", timerName+".timer")
	dir := systemdDir()
	for _, name := range []string{timerName + ".timer", timerName + ".service"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return run("systemctl", "--user", "daemon-reload")
}

// --- cron (Linux without systemd, BSD) ---

func cronLine(exe, data string) string {
	return fmt.Sprintf("* * * * * cd %s && %s schedule run >> %s 2>&1 %s",
		shQuote(data), shQuote(exe), shQuote(filepath.Join(data, "schedule.log")), cronMarker)
}

// withoutCronLines removes our lines from a crontab.
func withoutCronLines(table string) string {
	var keep []string
	for _, line := range strings.Split(table, "\n") {
		if !strings.Contains(line, cronMarker) {
			keep = append(keep, line)
		}
	}
	return strings.TrimRight(strings.Join(keep, "\n"), "\n")
}

func readCrontab() (string, error) {
	if _, err := exec.LookPath("crontab"); err != nil {
		return "", errors.New("neither systemd nor cron is available")
	}
	out, err := exec.Command("crontab", "-l").Output()
	if err != nil {
		// "no crontab for user" exits with an error; treat it as empty.
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", nil
		}
		return "", err
	}
	return string(out), nil
}

func writeCrontab(table string) error {
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(table)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("crontab: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func installCron(exe, data string) error {
	table, err := readCrontab()
	if err != nil {
		return err
	}
	table = withoutCronLines(table)
	if table != "" {
		table += "\n"
	}
	return writeCrontab(table + cronLine(exe, data) + "\n")
}

func uninstallCron() error {
	table, err := readCrontab()
	if err != nil || !strings.Contains(table, cronMarker) {
		return nil
	}
	table = withoutCronLines(table)
	if table != "" {
		table += "\n"
	}
	return writeCrontab(table)
}

// --- macOS: launchd agent ---

func launchdPlistPath() string {
	return filepath.Join(homeDir(), "Library", "LaunchAgents", launchdLabel+".plist")
}

func launchdPlist(exe, data string) string {
	x := html.EscapeString
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchdLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + x(exe) + `</string>
		<string>schedule</string>
		<string>run</string>
	</array>
	<key>WorkingDirectory</key>
	<string>` + x(data) + `</string>
	<key>StartInterval</key>
	<integer>60</integer>
	<key>RunAtLoad</key>
	<true/>
	<key>StandardOutPath</key>
	<string>` + x(filepath.Join(data, "schedule.log")) + `</string>
	<key>StandardErrorPath</key>
	<string>` + x(filepath.Join(data, "schedule.log")) + `</string>
</dict>
</plist>
`
}

func launchdDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func installLaunchd(exe, data string) error {
	path := launchdPlistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_ = run("launchctl", "bootout", launchdDomain()+"/"+launchdLabel)
	if err := os.WriteFile(path, []byte(launchdPlist(exe, data)), 0o644); err != nil {
		return err
	}
	if err := run("launchctl", "bootstrap", launchdDomain(), path); err != nil {
		// Older macOS
		if err2 := run("launchctl", "load", "-w", path); err2 != nil {
			return err
		}
	}
	return nil
}

func uninstallLaunchd() error {
	path := launchdPlistPath()
	if err := run("launchctl", "bootout", launchdDomain()+"/"+launchdLabel); err != nil {
		_ = run("launchctl", "unload", "-w", path)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// --- Windows: Task Scheduler ---

// windowsLauncherScript starts the program hidden: Task Scheduler would
// otherwise flash a console window every minute.
func windowsLauncherScript(exe, data string) string {
	vb := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	return "' Starts \"whatsapp-tui schedule run\" without a window. Task Scheduler runs this every minute.\r\n" +
		"' Remove with: whatsapp-tui schedule uninstall\r\n" +
		"Set shell = CreateObject(\"WScript.Shell\")\r\n" +
		"shell.CurrentDirectory = " + vb(data) + "\r\n" +
		"shell.Run " + vb(`"`+exe+`" schedule run`) + ", 0, True\r\n"
}

func installWindowsTask(exe, data string) error {
	launcher := filepath.Join(data, windowsLauncher)
	if err := os.WriteFile(launcher, []byte(windowsLauncherScript(exe, data)), 0o644); err != nil {
		return err
	}
	return run("schtasks", "/Create", "/F", "/SC", "MINUTE", "/MO", "1", "/TN", windowsTask,
		"/TR", `wscript.exe //B //NoLogo "`+launcher+`"`)
}

func uninstallWindowsTask() error {
	if err := run("schtasks", "/Query", "/TN", windowsTask); err != nil {
		return nil // not installed
	}
	return run("schtasks", "/Delete", "/F", "/TN", windowsTask)
}
