package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"whatsapp-tui/history"
	"whatsapp-tui/schedule"
	"whatsapp-tui/whatsapp"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// Mute, pin and star, synced with the phone like archive. /mute and /pin act
// on the open chat; m and p toggle them in Recent chats; s in /act stars a
// message. Pinned chats sort to the top of the list, muted ones say so, and
// starred bubbles carry ★ next to the time.

const defaultMute = 8 * time.Hour

type settingsResult struct {
	chat   string
	what   string // "Muted Avery for 8 hours", for the status line
	synced bool
	err    error

	mute       bool
	mutedUntil time.Time
	pin        bool
	pinned     bool
	star       bool
	messageID  string
	starred    bool
}

type settingsEventMsg whatsapp.SettingsEvent

// chatSettings returns a chat's mute/pin state, looked up once and kept
// current by events from the phone.
func (m *Model) chatSettings(chat string) whatsapp.ChatSettings {
	if s, ok := m.settings[chat]; ok {
		return s
	}
	s := whatsapp.GetChatSettings(m.client, chat)
	if m.settings != nil {
		m.settings[chat] = s
	}
	return s
}

func (m *Model) isMuted(chat string) bool {
	return m.chatSettings(chat).Muted(time.Now())
}

func (m *Model) isPinned(chat string) bool {
	return m.chatSettings(chat).Pinned
}

// sortPinnedFirst moves pinned chats to the top, keeping each group's order.
func (m *Model) sortPinnedFirst(list []history.Conversation) {
	sort.SliceStable(list, func(i, j int) bool {
		return m.isPinned(list[i].ChatJID) && !m.isPinned(list[j].ChatJID)
	})
}

// parseMuteArg reads "", "8h", "1w", "always", "off" or a duration such as
// "30m" or "2 days". mute is false for "off".
func parseMuteArg(arg string) (mute bool, d time.Duration, label string, err error) {
	arg = strings.ToLower(strings.TrimSpace(arg))
	switch arg {
	case "":
		return true, defaultMute, "for 8 hours", nil
	case "off", "no", "unmute":
		return false, 0, "", nil
	case "always", "forever":
		return true, 0, "always", nil
	case "1w", "week", "1 week":
		return true, 7 * 24 * time.Hour, "for 1 week", nil
	}
	d, err = schedule.ParseDuration(arg)
	if err != nil || d <= 0 {
		return false, 0, "", fmt.Errorf("use /mute, /mute 1w, /mute always or /mute off")
	}
	return true, d, "for " + schedule.DescribeDuration(d), nil
}

func (m *Model) commandMute(args string) bubbletea.Cmd {
	if !m.requireChat("mute") {
		return nil
	}
	mute, d, label, err := parseMuteArg(args)
	if err != nil {
		m.statusMessage = "⚠️ " + err.Error()
		return nil
	}
	if strings.TrimSpace(args) == "" && m.isMuted(m.activeChat) {
		mute = false // /mute on a muted chat unmutes it
	}
	return m.muteCmd(m.activeChat, mute, d, label)
}

func (m *Model) muteCmd(chat string, mute bool, d time.Duration, label string) bubbletea.Cmd {
	if m.isSyncing {
		m.statusMessage = "Please wait for the last change to sync"
		return nil
	}
	name := m.chatName(chat)
	what := "Unmuted " + name
	if mute {
		what = "Muted " + name + " " + label
		m.statusMessage = "Muting " + name + "..."
	} else {
		m.statusMessage = "Unmuting " + name + "..."
	}
	m.isSyncing = true
	client := m.client
	return func() bubbletea.Msg {
		res := settingsResult{chat: chat, what: what, mute: true}
		if mute {
			res.mutedUntil = whatsapp.MutedForever
			if d > 0 {
				res.mutedUntil = time.Now().Add(d)
			}
		}
		if client == nil {
			res.err = fmt.Errorf("not connected")
			return res
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res.synced, res.err = whatsapp.SetMuted(ctx, client, chat, mute, d)
		return res
	}
}

func (m *Model) commandPin() bubbletea.Cmd {
	if !m.requireChat("pin") {
		return nil
	}
	return m.pinCmd(m.activeChat, !m.isPinned(m.activeChat))
}

func (m *Model) pinCmd(chat string, pin bool) bubbletea.Cmd {
	if m.isSyncing {
		m.statusMessage = "Please wait for the last change to sync"
		return nil
	}
	name := m.chatName(chat)
	what := "Unpinned " + name
	m.statusMessage = "Unpinning " + name + "..."
	if pin {
		what = "Pinned " + name
		m.statusMessage = "Pinning " + name + "..."
	}
	m.isSyncing = true
	client := m.client
	return func() bubbletea.Msg {
		res := settingsResult{chat: chat, what: what, pin: true, pinned: pin}
		if client == nil {
			res.err = fmt.Errorf("not connected")
			return res
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res.synced, res.err = whatsapp.SetPinned(ctx, client, chat, pin)
		return res
	}
}

// toggleStar stars or unstars a message: history.db at once, then the phone.
func (m *Model) toggleStar(i int) bubbletea.Cmd {
	msg := m.chatMessages[i]
	if msg.WaID == "" || msg.Text == history.DeletedText {
		m.statusMessage = "⚠️ This message can't be starred"
		return nil
	}
	starred := !msg.Starred
	if m.store != nil {
		if _, err := m.store.SetStarred(msg.WaID, starred); err != nil {
			m.statusMessage = "❌ Could not star the message: " + err.Error()
			return nil
		}
	}
	m.chatMessages[i].Starred = starred
	what := "Unstarred the message"
	if starred {
		what = "Starred the message"
	}
	m.statusMessage = what
	client, chat := m.client, m.activeChat
	return func() bubbletea.Msg {
		res := settingsResult{chat: chat, what: what, star: true, messageID: msg.WaID, starred: starred}
		if client == nil {
			return res // kept on this device; nothing to sync
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		res.synced, res.err = whatsapp.SetStarred(ctx, client, chat, msg.SenderJID, msg.WaID, msg.FromMe, starred)
		return res
	}
}

func (m *Model) handleSettingsResult(msg settingsResult) {
	if !msg.star {
		m.isSyncing = false
	}
	if msg.err != nil {
		if msg.star {
			m.statusMessage = "⚠️ " + msg.what + " here, but couldn't sync it with your phone: " + msg.err.Error()
			return
		}
		m.statusMessage = "❌ " + msg.err.Error()
		return
	}
	m.applySettings(settingsEventMsg{Chat: msg.chat, Mute: msg.mute, MutedUntil: msg.mutedUntil,
		Pin: msg.pin, Pinned: msg.pinned})
	m.statusMessage = "✅ " + msg.what
	if !msg.synced && m.client != nil {
		m.statusMessage += " on this device only (couldn't sync with your phone)"
	}
}

// applySettings records a mute/pin/star change from us or the phone.
func (m *Model) applySettings(ev settingsEventMsg) {
	if m.settings == nil {
		m.settings = map[string]whatsapp.ChatSettings{}
	}
	if ev.Mute || ev.Pin {
		s := m.chatSettings(ev.Chat)
		if ev.Mute {
			s.MutedUntil = ev.MutedUntil
		}
		if ev.Pin {
			s.Pinned = ev.Pinned
		}
		m.settings[ev.Chat] = s
		if m.step == 3 {
			m.refreshConversations()
			m.sortPinnedFirst(m.chatList) // also without a store (refresh is a no-op then)
			m.adjustConvScroll()
		}
	}
	if ev.Star && ev.MessageID != "" {
		if m.store != nil {
			_, _ = m.store.SetStarred(ev.MessageID, ev.Starred)
		}
		for i := range m.chatMessages {
			if m.chatMessages[i].WaID == ev.MessageID {
				m.chatMessages[i].Starred = ev.Starred
			}
		}
	}
}

// waitForSettings blocks until the next mute, pin or star change arrives.
func (m Model) waitForSettings() bubbletea.Cmd {
	if m.settingsEvents == nil {
		return nil
	}
	return func() bubbletea.Msg {
		ev, ok := <-m.settingsEvents
		if !ok {
			return nil
		}
		return settingsEventMsg(ev)
	}
}

// listStatus is the extra state shown before a chat row's time.
func (m *Model) listStatus(chat string) string {
	var parts []string
	if m.isPinned(chat) {
		parts = append(parts, "Pinned")
	}
	if m.isMuted(chat) {
		parts = append(parts, "Muted")
	}
	return strings.Join(parts, "  ·  ")
}
