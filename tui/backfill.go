package tui

import (
	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// Images saved while the app was closed (by the daemon, `send` or `schedule
// run`) have no file in media/: only live messages are downloaded as they
// arrive. Opening a chat queues its missing images, newest first, and
// downloads a few at a time; each result starts the next. These downloads
// stay quiet in the status line; the bubble shows progress and failures.

const imageBackfillParallel = 4

// queueMissingImages lists the open chat's images that need a download.
func (m *Model) queueMissingImages() bubbletea.Cmd {
	m.imageQueue = m.imageQueue[:0]
	if m.client == nil {
		return nil
	}
	for i := len(m.chatMessages) - 1; i >= 0; i-- {
		msg := m.chatMessages[i]
		// Earlier failures are retried: they are often a download attempted
		// before the connection was up.
		if needsImageDownload(msg) && !m.mediaPending[msg.WaID] {
			m.imageQueue = append(m.imageQueue, msg)
		}
	}
	return m.nextImageDownloads(imageBackfillParallel)
}

func needsImageDownload(msg history.Message) bool {
	return msg.MediaType == "image" && msg.WaID != "" && len(msg.MediaRaw) > 0 &&
		(msg.MediaPath == "" || !fileExists(msg.MediaPath))
}

// nextImageDownloads starts up to n queued downloads.
func (m *Model) nextImageDownloads(n int) bubbletea.Cmd {
	var cmds []bubbletea.Cmd
	for len(cmds) < n && len(m.imageQueue) > 0 {
		msg := m.imageQueue[0]
		m.imageQueue = m.imageQueue[1:]
		if msg.ChatJID != m.activeChat || m.mediaPending[msg.WaID] {
			continue
		}
		var raw waE2E.Message
		if err := proto.Unmarshal(msg.MediaRaw, &raw); err != nil {
			continue
		}
		m.mediaPending[msg.WaID] = true
		if m.backfilling == nil {
			m.backfilling = map[string]bool{}
		}
		m.backfilling[msg.WaID] = true
		cmds = append(cmds, m.downloadImageCmd(msg, &raw))
	}
	return bubbletea.Batch(cmds...)
}
