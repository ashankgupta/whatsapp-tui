package tui

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Transfers show a live progress bar in the status band while media is
// uploaded or downloaded: bytes moved of the total, percent, speed and time
// left. trackTransfer runs the work in the background with a context that
// whatsapp.WithProgress counts, and streams transferProgressMsg about ten
// times a second over a channel the UI re-arms after each message (like the
// event listeners), then transferDoneMsg and finally the work's own result.

// transferIDs numbers transfers. It is global so value-receiver commands
// can start one without touching the Model; the Model learns about a
// transfer from its first progress message.
var transferIDs atomic.Int64

const transferTick = 100 * time.Millisecond

// transferState is what the progress bar draws.
type transferState struct {
	id      int64
	verb    string // "Uploading" or "Downloading"
	name    string
	done    int64
	total   int64
	started time.Time
}

type transferProgressMsg struct {
	transferState
	ch <-chan bubbletea.Msg
}

type transferDoneMsg struct {
	id int64
	ch <-chan bubbletea.Msg
}

// trackTransfer wraps work, which must pass ctx (or a child of it) to the
// whatsmeow upload or download, so its bytes are counted.
func trackTransfer(verb, name string, work func(ctx context.Context) bubbletea.Msg) bubbletea.Cmd {
	id := transferIDs.Add(1)
	return func() bubbletea.Msg {
		ch := make(chan bubbletea.Msg)
		go runTransfer(transferState{id: id, verb: verb, name: name, started: time.Now()}, ch, work)
		return <-ch
	}
}

func runTransfer(state transferState, ch chan bubbletea.Msg, work func(ctx context.Context) bubbletea.Msg) {
	var done, total atomic.Int64
	ctx := whatsapp.WithProgress(context.Background(), func(d, t int64) {
		done.Store(d)
		total.Store(t)
	})
	result := make(chan bubbletea.Msg, 1)
	go func() { result <- work(ctx) }()

	tick := time.NewTicker(transferTick)
	defer tick.Stop()
	var recv <-chan bubbletea.Msg = ch
	for {
		select {
		case msg := <-result:
			ch <- transferDoneMsg{id: state.id, ch: recv}
			ch <- msg
			return
		case <-tick.C:
			d, t := done.Load(), total.Load()
			if d == state.done && t == state.total {
				continue
			}
			state.done, state.total = d, t
			ch <- transferProgressMsg{transferState: state, ch: recv}
		}
	}
}

// waitTransfer receives the next message of a running transfer.
func waitTransfer(ch <-chan bubbletea.Msg) bubbletea.Cmd {
	return func() bubbletea.Msg { return <-ch }
}

// handleTransferProgress records progress and keeps listening.
func (m *Model) handleTransferProgress(msg transferProgressMsg) bubbletea.Cmd {
	if m.transfers == nil {
		m.transfers = map[int64]*transferState{}
	}
	state := msg.transferState
	m.transfers[state.id] = &state
	return waitTransfer(msg.ch)
}

// handleTransferDone forgets the transfer and waits for the work's result.
func (m *Model) handleTransferDone(msg transferDoneMsg) bubbletea.Cmd {
	delete(m.transfers, msg.id)
	return waitTransfer(msg.ch)
}

// activeTransfer is the newest transfer that knows its size; the bar
// waits for the first bytes so cached files never flash an empty bar.
func (m Model) activeTransfer() *transferState {
	var newest *transferState
	for _, t := range m.transfers {
		if t.total > 0 && (newest == nil || t.id > newest.id) {
			newest = t
		}
	}
	return newest
}

// renderTransfer draws one status-band line:
//
//   - Uploading report.pdf  ━━━━━━━━━──────  4.2 MB / 10 MB · 42% · 1.3 MB/s · 5s left
func (m Model) renderTransfer(t *transferState, width int) string {
	done := min(t.done, t.total)
	pct := float64(done) / float64(t.total)

	// Stats from fullest to barest; the first that leaves room for a
	// readable bar wins, so narrow terminals drop time left, then speed.
	core := fmt.Sprintf("%s / %s · %d%%", humanSize(done), humanSize(t.total), int(pct*100))
	var speed, left string
	if elapsed := time.Since(t.started).Seconds(); elapsed >= 0.5 && done > 0 {
		rate := float64(done) / elapsed
		speed = " · " + humanSize(int64(rate)) + "/s"
		if done < t.total {
			left = " · " + shortDuration(time.Duration(float64(t.total-done)/rate*float64(time.Second))) + " left"
		}
	}
	var tail string
	if done >= t.total && t.verb == "Uploading" {
		tail = " · sending"
	}
	if extra := len(m.transfers) - 1; extra > 0 {
		tail += fmt.Sprintf(" · +%d more", extra)
	}
	options := []string{core + speed + left + tail, core + speed + tail, core + tail, core}

	const minBar, maxBar, minName, gaps = 10, 40, 8, 4
	label := "• " + t.verb + " "
	nameWidth := lipgloss.Width(t.name)
	stats := options[len(options)-1]
	for _, option := range options {
		if lipgloss.Width(label)+min(nameWidth, minName)+gaps+minBar+lipgloss.Width(option) <= width {
			stats = option
			break
		}
	}
	room := width - lipgloss.Width(label) - gaps - lipgloss.Width(stats)
	barWidth := max(4, min(maxBar, room-nameWidth))
	if room-nameWidth < minBar {
		barWidth = max(4, min(minBar, room-minName))
		nameWidth = max(1, min(nameWidth, room-barWidth))
	}
	filled := int(pct * float64(barWidth))
	bar := accentStyle.Render(strings.Repeat("━", filled)) + mutedStyle.Render(strings.Repeat("─", barWidth-filled))

	line := accentStyle.Render(label) + normalStyle.Render(truncate(t.name, nameWidth)) + "  " +
		bar + "  " + secondaryStyle.Render(stats)
	if lipgloss.Width(line) > width {
		// Extremely narrow: keep the bar and percentage only.
		line = accentStyle.Render("• ") + bar + "  " + secondaryStyle.Render(fmt.Sprintf("%d%%", int(pct*100)))
	}
	return line
}

// shortDuration formats time left as 45s, 3m 20s or 1h 5m.
func shortDuration(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", max(1, s))
	case s < 3600:
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	default:
		return fmt.Sprintf("%dh %dm", s/3600, (s%3600)/60)
	}
}

// transferName labels a download: the file name, or what kind of media it is.
func transferName(rec history.Message) string {
	if rec.MediaName != "" {
		return rec.MediaName
	}
	if kind := playKind(rec); kind != "" {
		return mediaNoun(kind)
	}
	return rec.MediaType
}
