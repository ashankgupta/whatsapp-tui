package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// /poll Question | option | option [...] sends a poll; "-m" (or "--multi")
// first allows several answers. WhatsApp allows 2–12 distinct options.
// The poll is stored with the same text that received polls get.

const (
	minPollOptions = 2
	maxPollOptions = 12
)

type pollSpec struct {
	question string
	options  []string
	multi    bool
}

func parsePoll(args string) (pollSpec, error) {
	var spec pollSpec
	args = strings.TrimSpace(args)
	for _, flag := range []string{"-m ", "--multi "} {
		if strings.HasPrefix(args, flag) {
			spec.multi = true
			args = strings.TrimSpace(args[len(flag):])
		}
	}
	usage := fmt.Errorf("use /poll Question | option 1 | option 2  (-m first for several answers)")
	parts := strings.Split(args, "|")
	if len(parts) < 1+minPollOptions {
		return spec, usage
	}
	spec.question = strings.TrimSpace(parts[0])
	if spec.question == "" {
		return spec, usage
	}
	seen := map[string]bool{}
	for _, p := range parts[1:] {
		opt := strings.TrimSpace(p)
		if opt == "" {
			continue
		}
		if seen[strings.ToLower(opt)] {
			return spec, fmt.Errorf("poll options must be different (%q is there twice)", opt)
		}
		seen[strings.ToLower(opt)] = true
		spec.options = append(spec.options, opt)
	}
	switch {
	case len(spec.options) < minPollOptions:
		return spec, usage
	case len(spec.options) > maxPollOptions:
		return spec, fmt.Errorf("a poll can have at most %d options", maxPollOptions)
	}
	return spec, nil
}

func (m *Model) commandPoll(args string) bubbletea.Cmd {
	if !m.requireChat("poll") {
		return nil
	}
	spec, err := parsePoll(args)
	if err != nil {
		m.statusMessage = "⚠️ " + err.Error()
		return nil
	}
	if m.isSending || m.isUploading {
		m.statusMessage = "Please wait for the current send to finish"
		return nil
	}
	if m.client == nil {
		m.statusMessage = "❌ Not connected"
		return nil
	}
	m.isSending = true
	m.statusMessage = "Sending poll..."
	client, chat := m.client, m.activeChat
	return func() bubbletea.Msg {
		selectable := 1
		if spec.multi {
			selectable = 0 // WhatsApp: 0 means any number of answers
		}
		out := client.BuildPollCreation(spec.question, spec.options, selectable)
		recipient, err := chatRecipient(chat)
		if err != nil {
			return sendMessageResult{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		resp, err := client.SendMessage(ctx, recipient, out)
		if err != nil {
			return sendMessageResult{err: err}
		}
		return sendMessageResult{text: whatsapp.Describe(out), chatJID: chat, msgID: string(resp.ID), time: resp.Timestamp}
	}
}
