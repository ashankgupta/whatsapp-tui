package tui

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type fakeTransferResult struct{ n int }

func TestTrackTransferStreamsProgress(t *testing.T) {
	const size = 2 << 20
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(size))
		chunk := bytes.Repeat([]byte("y"), size/8)
		for i := 0; i < 8; i++ { // slow enough for several ticks
			w.Write(chunk)
			w.(http.Flusher).Flush()
			time.Sleep(60 * time.Millisecond)
		}
	}))
	defer srv.Close()
	client := whatsapp.NewProgressHTTPClient()
	defer client.CloseIdleConnections()

	cmd := trackTransfer("Downloading", "report.pdf", func(ctx context.Context) bubbletea.Msg {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		resp, err := client.Do(req)
		if err != nil {
			return fakeTransferResult{-1}
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return fakeTransferResult{len(data)}
	})

	m := syntheticModel(110, 30, 1)
	m.statusMessage = "Downloading report.pdf..."
	var progress []transferState
	sawBar := false
	for i := 0; i < 1000 && cmd != nil; i++ {
		switch msg := cmd().(type) {
		case transferProgressMsg:
			cmd = m.handleTransferProgress(msg)
			progress = append(progress, msg.transferState)
			if line := ansi.Strip(m.renderStatus()); strings.Contains(line, "report.pdf") && strings.Contains(line, "MB") {
				sawBar = true
			}
		case transferDoneMsg:
			cmd = m.handleTransferDone(msg)
		case fakeTransferResult:
			if msg.n != size {
				t.Errorf("work read %d bytes", msg.n)
			}
			cmd = nil
		default:
			t.Fatalf("unexpected message %T", msg)
		}
	}
	if cmd != nil {
		t.Fatal("transfer never finished")
	}
	if len(progress) < 3 {
		t.Fatalf("only %d progress updates", len(progress))
	}
	if last := progress[len(progress)-1]; last.total != size || last.done == 0 {
		t.Errorf("last progress = %d/%d", last.done, last.total)
	}
	if !sawBar {
		t.Error("the status band never showed the progress bar")
	}
	if len(m.transfers) != 0 || m.activeTransfer() != nil {
		t.Error("finished transfer still shown")
	}
}

func TestRenderTransferFits(t *testing.T) {
	state := &transferState{id: 1, verb: "Uploading", name: "quarterly-financial-report-final-v2.pdf",
		done: 4400000, total: 10485760, started: time.Now().Add(-3 * time.Second)}
	for _, width := range []int{160, 100, 70, 50} {
		m := syntheticModel(width, 30, 1)
		m.statusMessage = "Uploading..."
		m.transfers = map[int64]*transferState{1: state}
		line := m.renderStatus()
		plain := ansi.Strip(line)
		wants := []string{"Uploading", "4.2 MB / 10 MB", "41%", "━", "─"}
		if width >= 100 {
			wants = append(wants, "/s", "left") // narrow terminals drop these first
		}
		for _, want := range wants {
			if !strings.Contains(plain, want) {
				t.Errorf("width %d: %q missing from %q", width, want, plain)
			}
		}
		if got := lipgloss.Width(line); got > width-2 {
			t.Errorf("width %d: progress line is %d wide: %q", width, got, plain)
		}
		if got := len(strings.Split(m.View(), "\n")); got != 30 {
			t.Errorf("width %d: view has %d lines", width, got)
		}
		if m.statusLines() != 2 {
			t.Errorf("width %d: status band is %d lines", width, m.statusLines())
		}
	}
}

func TestShortDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		300 * time.Millisecond: "1s", 45 * time.Second: "45s", 200 * time.Second: "3m 20s", 3900 * time.Second: "1h 5m",
	} {
		if got := shortDuration(d); got != want {
			t.Errorf("shortDuration(%v) = %q, want %q", d, got, want)
		}
	}
}
