package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// /export writes the open chat to downloads/ as Markdown (default) or plain
// text in WhatsApp's own export layout. The whole chat is read from
// history.db, not only the loaded part. Names are resolved and the text is
// built in Update (a fast local read); only the file write runs in a Cmd.

type exportResult struct {
	path  string
	count int
	err   error
}

// exportLine is one message ready for export: names already resolved.
type exportLine struct {
	when   time.Time
	sender string
	text   string
	quote  string // "Name: quoted text" for replies
	marks  []string
}

func (m *Model) commandExport(args string) bubbletea.Cmd {
	if !m.requireChat("export") {
		return nil
	}
	if m.store == nil {
		m.statusMessage = "❌ There is no history to export"
		return nil
	}
	format := strings.ToLower(strings.TrimSpace(args))
	if format != "" && format != "md" && format != "txt" {
		m.statusMessage = "⚠️ Use /export or /export txt"
		return nil
	}
	messages, err := m.store.AllMessages(m.activeChat)
	if err != nil {
		m.statusMessage = "❌ Could not read the chat: " + err.Error()
		return nil
	}
	if len(messages) == 0 {
		m.statusMessage = "⚠️ This chat has no messages to export"
		return nil
	}
	lines := make([]exportLine, 0, len(messages))
	for _, msg := range messages {
		line := exportLine{when: msg.Timestamp, sender: m.senderName(msg), text: exportText(msg)}
		if msg.ReplyID != "" {
			line.quote = m.quoteLabel(msg) + ": " + singleLine(msg.ReplyText)
		}
		if msg.Forwarded {
			line.marks = append(line.marks, "forwarded")
		}
		if msg.Edited {
			line.marks = append(line.marks, "edited")
		}
		if msg.Starred {
			line.marks = append(line.marks, "starred")
		}
		lines = append(lines, line)
	}

	name := m.chatName(m.activeChat)
	now := time.Now()
	var content, ext string
	if format == "txt" {
		content, ext = exportPlain(lines), ".txt"
	} else {
		content, ext = exportMarkdown(name, lines, now), ".md"
	}
	file := safeFileName(name) + " - " + now.Format("2006-01-02") + ext
	m.statusMessage = "Exporting " + name + "..."
	return func() bubbletea.Msg {
		if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
			return exportResult{err: err}
		}
		path, err := uniqueDownloadPath(downloadsDir, file)
		if err != nil {
			return exportResult{err: err}
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return exportResult{err: err}
		}
		return exportResult{path: path, count: len(lines)}
	}
}

func (m *Model) handleExportResult(msg exportResult) {
	if msg.err != nil {
		m.statusMessage = "❌ Export failed: " + msg.err.Error()
		return
	}
	m.statusMessage = fmt.Sprintf("✅ Exported %s to %s", countOf(msg.count, "message"), filepath.ToSlash(msg.path))
}

// exportText is a message's text, with media described by its label.
func exportText(msg history.Message) string {
	text := msg.Text
	if msg.MediaType != "" {
		label := messageMediaLabel(msg)
		if text == "" || !strings.Contains(text, label) {
			text = strings.TrimSpace(label + " " + text)
		}
	}
	return text
}

// exportMarkdown: a title, a heading per day, then one entry per message.
func exportMarkdown(name string, lines []exportLine, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Chat with %s\n\n", name)
	fmt.Fprintf(&b, "_Exported from whatsapp-tui on %s · %s_\n", now.Format("2 January 2006"), countOf(len(lines), "message"))
	var day string
	for _, l := range lines {
		if d := l.when.Format("Monday, 2 January 2006"); d != day {
			day = d
			fmt.Fprintf(&b, "\n## %s\n\n", day)
		}
		fmt.Fprintf(&b, "**%s %s:**", l.when.Format("15:04"), l.sender)
		if len(l.marks) > 0 {
			fmt.Fprintf(&b, " _(%s)_", strings.Join(l.marks, ", "))
		}
		b.WriteString("\n")
		if l.quote != "" {
			fmt.Fprintf(&b, "> %s\n", l.quote)
		}
		// Two trailing spaces keep the message's own line breaks.
		b.WriteString(strings.ReplaceAll(l.text, "\n", "  \n"))
		b.WriteString("\n\n")
	}
	return b.String()
}

// exportPlain follows WhatsApp's export: "[date time] Name: text".
func exportPlain(lines []exportLine) string {
	var b strings.Builder
	for _, l := range lines {
		text := l.text
		if l.quote != "" {
			text = "(replying to " + l.quote + ") " + text
		}
		if len(l.marks) > 0 {
			text += " (" + strings.Join(l.marks, ", ") + ")"
		}
		fmt.Fprintf(&b, "[%s] %s: %s\n", l.when.Format("02/01/2006, 15:04"), l.sender, text)
	}
	return b.String()
}

// safeFileName removes characters that are not allowed in file names on
// Windows, macOS or Linux.
func safeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	name = strings.Trim(name, ". ")
	if name == "" {
		return "chat"
	}
	return truncate(name, 80)
}
