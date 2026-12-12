package tui

import (
	"fmt"
	"testing"

	"whatsapp-tui/history"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestMissingImagesDownloadOnOpenQuietly(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	m.client = &whatsmeow.Client{} // never used: the commands are not run
	have := writeTestPNG(t, 4, 4)  // an image that is already downloaded
	raw, _ := proto.Marshal(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{URL: proto.String("https://mmg/x")}})
	for i := 0; i < 6; i++ {
		m.chatMessages = append(m.chatMessages, history.Message{ChatJID: m.activeChat, WaID: fmt.Sprint("img", i), MediaType: "image", MediaRaw: raw})
	}
	// Already downloaded, or without the original message: skipped.
	m.chatMessages = append(m.chatMessages,
		history.Message{ChatJID: m.activeChat, WaID: "have", MediaType: "image", MediaRaw: raw, MediaPath: have},
		history.Message{ChatJID: m.activeChat, WaID: "noraw", MediaType: "image"})

	if cmd := m.queueMissingImages(); cmd == nil {
		t.Fatal("nothing queued")
	}
	if len(m.mediaPending) != imageBackfillParallel || len(m.imageQueue) != 2 {
		t.Fatalf("pending %d, queued %d", len(m.mediaPending), len(m.imageQueue))
	}
	if !m.mediaPending["img5"] || m.mediaPending["img0"] {
		t.Error("newest images should go first")
	}

	// A finished download starts the next one without a status message.
	m.Update(mediaResult{waID: "img5", chatJID: m.activeChat, mediaType: "image", path: have})
	if !m.mediaPending["img1"] || len(m.imageQueue) != 1 {
		t.Errorf("next not started: pending=%v queue=%d", m.mediaPending, len(m.imageQueue))
	}
	m.Update(mediaResult{waID: "img4", chatJID: m.activeChat, mediaType: "image", err: fmt.Errorf("gone")})
	if m.statusMessage != "" {
		t.Errorf("background download set status %q", m.statusMessage)
	}
	if m.mediaErrors["img4"] == "" || len(m.imageQueue) != 0 {
		t.Error("failure not marked on the bubble, or queue not advanced")
	}
}
