package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// paneWidth is the full terminal width. Screens fill the available space;
// wayfinding lives in the header and footer, and recent chats stay one Tab
// away.
func (m Model) paneWidth() int {
	return max(1, m.terminalWidth)
}

// fitLine pads or truncates a styled line to exactly width columns.
func fitLine(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) > width {
		return ansi.Truncate(s, width, "…")
	}
	return padRight(s, width)
}

// frameBody pads each body line to the terminal width on the dark chat
// surface. Header and footer bars keep their own slate fill.
func (m Model) frameBody(lines []string) []string {
	width := max(1, m.terminalWidth)
	for i := range lines {
		lines[i] = withBackground(fitLine(lines[i], width), colorBody, width)
	}
	return lines
}
