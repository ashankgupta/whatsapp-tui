package whatsapp

import (
	"context"
	"errors"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Mute, pin and star sync through WhatsApp's app state like archive does
// (archive.go): the change is sent as a patch, a broken copy is repaired,
// and as a last resort mute and pin are applied on this device only. Stars
// live in our own history.db; the patch only tells the phone.

// MutedForever is the mute end whatsmeow stores for "always".
var MutedForever = store.MutedForever

// ChatSettings is the mute and pin state of a chat.
type ChatSettings struct {
	MutedUntil time.Time
	Pinned     bool
}

// Muted reports whether the chat is muted at now.
func (s ChatSettings) Muted(now time.Time) bool {
	return !s.MutedUntil.IsZero() && s.MutedUntil.After(now)
}

// GetChatSettings reads a chat's mute and pin state from the settings
// whatsmeow keeps in sync with the phone. Like IsArchived, the LID copy wins
// for direct chats when both exist.
func GetChatSettings(client *whatsmeow.Client, chat string) ChatSettings {
	if client == nil || client.Store == nil || client.Store.ChatSettings == nil {
		return ChatSettings{}
	}
	jid, err := chatJID(chat)
	if err != nil {
		return ChatSettings{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if lid, ok := lidFor(ctx, client, jid); ok {
		if s, err := client.Store.ChatSettings.GetChatSettings(ctx, lid); err == nil && s.Found {
			return ChatSettings{MutedUntil: s.MutedUntil, Pinned: s.Pinned}
		}
	}
	if s, err := client.Store.ChatSettings.GetChatSettings(ctx, jid); err == nil && s.Found {
		return ChatSettings{MutedUntil: s.MutedUntil, Pinned: s.Pinned}
	}
	return ChatSettings{}
}

// patchJID is the JID a settings patch should name: the LID for direct
// chats when known, as newer WhatsApp versions use it.
func patchJID(ctx context.Context, client *whatsmeow.Client, chat string) (types.JID, error) {
	jid, err := chatJID(chat)
	if err != nil {
		return jid, err
	}
	if lid, ok := lidFor(ctx, client, jid); ok {
		return lid, nil
	}
	return jid, nil
}

// localFallback reports whether a failed sync may be applied on this device.
func localFallback(err error) bool {
	return errors.Is(err, whatsmeow.ErrAppStateUpdate) || errors.Is(err, appstate.ErrKeyNotFound)
}

// SetMuted mutes a chat for d (0 = always) or unmutes it.
func SetMuted(ctx context.Context, client *whatsmeow.Client, chat string, mute bool, d time.Duration) (synced bool, err error) {
	jid, err := patchJID(ctx, client, chat)
	if err != nil {
		return false, err
	}
	synced, err = sendPatch(ctx, client, appstate.BuildMute(jid, mute, d))
	if synced || !localFallback(err) {
		return synced, err
	}
	until := time.Time{}
	switch {
	case mute && d > 0:
		until = time.Now().Add(d)
	case mute:
		until = MutedForever
	}
	if putErr := client.Store.ChatSettings.PutMutedUntil(ctx, jid, until); putErr != nil {
		return false, archiveError(err)
	}
	return false, nil
}

// SetPinned pins or unpins a chat.
func SetPinned(ctx context.Context, client *whatsmeow.Client, chat string, pin bool) (synced bool, err error) {
	jid, err := patchJID(ctx, client, chat)
	if err != nil {
		return false, err
	}
	synced, err = sendPatch(ctx, client, appstate.BuildPin(jid, pin))
	if synced || !localFallback(err) {
		return synced, err
	}
	if putErr := client.Store.ChatSettings.PutPinned(ctx, jid, pin); putErr != nil {
		return false, archiveError(err)
	}
	return false, nil
}

// SetStarred stars or unstars a message on the phone and other devices.
// sender is the group participant who sent it; empty for direct chats and
// our own messages. The caller keeps the star in history.db either way.
func SetStarred(ctx context.Context, client *whatsmeow.Client, chat, sender, messageID string, fromMe, starred bool) (synced bool, err error) {
	target, err := patchJID(ctx, client, chat)
	if err != nil {
		return false, err
	}
	senderJID := target // BuildStar writes "0" when sender is the chat itself
	if sender != "" && !fromMe && target.Server == types.GroupServer {
		if senderJID, err = patchJID(ctx, client, sender); err != nil {
			return false, err
		}
	}
	return sendPatch(ctx, client, appstate.BuildStar(target, senderJID, types.MessageID(messageID), fromMe, starred))
}

// SettingsEvent reports a mute, pin or star change, usually made on the phone.
type SettingsEvent struct {
	Chat string

	Mute       bool // a mute change; MutedUntil is zero when unmuted
	MutedUntil time.Time

	Pin    bool // a pin change
	Pinned bool

	Star      bool // a star change on MessageID
	MessageID string
	Starred   bool
}

// ListenSettings streams mute, pin and star changes.
func ListenSettings(client *whatsmeow.Client) <-chan SettingsEvent {
	ch := make(chan SettingsEvent, 100)
	client.AddEventHandler(func(evt any) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var ev SettingsEvent
		switch e := evt.(type) {
		case *events.Mute:
			ev = SettingsEvent{Chat: keyForJID(ctx, client, e.JID), Mute: true}
			if e.Action.GetMuted() {
				ev.MutedUntil = MutedForever
				if end := e.Action.GetMuteEndTimestamp(); end > 0 {
					ev.MutedUntil = time.UnixMilli(end)
				}
			}
		case *events.Pin:
			ev = SettingsEvent{Chat: keyForJID(ctx, client, e.JID), Pin: true, Pinned: e.Action.GetPinned()}
		case *events.Star:
			ev = SettingsEvent{Chat: keyForJID(ctx, client, e.ChatJID), Star: true,
				MessageID: e.MessageID, Starred: e.Action.GetStarred()}
		default:
			return
		}
		select {
		case ch <- ev:
		default:
		}
	})
	return ch
}
