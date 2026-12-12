package whatsapp

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// IncomingMessage is a simplified representation of a WhatsApp message event.
type IncomingMessage struct {
	Sender      string
	PushName    string
	Chat        string
	Text        string
	Time        time.Time
	IsGroup     bool
	FromMe      bool
	ID          string
	IsReaction  bool
	TargetID    string // message a reaction, edit or delete applies to
	IsEdit      bool
	IsRevoke    bool
	MediaType   string
	MediaName   string
	Raw         *waE2E.Message
	ReplyID     string // message this one replies to
	ReplyText   string
	ReplySender string

	Forwarded    bool
	PreviewTitle string // link preview, when the sender attached one
	PreviewURL   string
}

// CallEvent is a simplified representation of a WhatsApp call event.
type CallEvent struct {
	Type     string // "offer", "end", or "answered"
	CallID   string
	From     string
	Caller   string
	IsGroup  bool
	IsVideo  bool
	GroupJID string
	Time     time.Time
}

// chatKey returns the identifier used to group messages into one conversation.
// Direct chats use the phone number (e.g. "919876543210"), groups use the full
// group JID (e.g. "1234567890-123456@g.us").
func chatKey(info types.MessageInfo) string {
	if info.IsGroup {
		return info.Chat.String()
	}

	jid := info.Chat
	if info.IsFromMe {
		if jid.Server == types.HiddenUserServer && !info.RecipientAlt.IsEmpty() {
			jid = info.RecipientAlt
		}
	} else if jid.Server == types.HiddenUserServer && !info.SenderAlt.IsEmpty() {
		jid = info.SenderAlt
	}

	if jid.Server == types.DefaultUserServer {
		return jid.User
	}
	return jid.String()
}

// senderKey returns the phone number of the sender when it can be resolved.
func senderKey(info types.MessageInfo) string {
	jid := info.Sender
	if jid.Server == types.HiddenUserServer && !info.SenderAlt.IsEmpty() {
		jid = info.SenderAlt
	}
	return jid.User
}

// Listen registers an event handler for message events and streams them on the
// returned channel.
func Listen(client *whatsmeow.Client) <-chan IncomingMessage {
	ch := make(chan IncomingMessage, 100)
	client.AddEventHandler(func(evt interface{}) {
		msg, ok := evt.(*events.Message)
		if !ok {
			return
		}

		if reaction := msg.Message.GetReactionMessage(); reaction != nil {
			if target := reaction.GetKey().GetID(); target != "" {
				select {
				case ch <- IncomingMessage{
					Sender:     senderKey(msg.Info),
					PushName:   msg.Info.PushName,
					Chat:       chatKey(msg.Info),
					Text:       reaction.GetText(),
					Time:       msg.Info.Timestamp,
					IsGroup:    msg.Info.IsGroup,
					FromMe:     msg.Info.IsFromMe,
					ID:         string(msg.Info.ID),
					IsReaction: true,
					TargetID:   target,
				}:
				default:
				}
			}
			return
		}

		if proto := msg.Message.GetProtocolMessage(); proto != nil {
			update := IncomingMessage{
				Sender:   senderKey(msg.Info),
				Chat:     chatKey(msg.Info),
				Time:     msg.Info.Timestamp,
				FromMe:   msg.Info.IsFromMe,
				TargetID: proto.GetKey().GetID(),
			}
			switch proto.GetType() {
			case waE2E.ProtocolMessage_REVOKE:
				update.IsRevoke = true
			case waE2E.ProtocolMessage_MESSAGE_EDIT:
				update.IsEdit = true
				update.Text = editedText(proto.GetEditedMessage())
			}
			if (update.IsRevoke || (update.IsEdit && update.Text != "")) && update.TargetID != "" {
				select {
				case ch <- update:
				default:
				}
			}
			return
		}

		c, visible := describe(msg.Message)
		if !visible {
			return
		}
		text, mediaType, mediaName := c.text, c.mediaType, c.mediaName
		var raw *waE2E.Message
		if c.media {
			raw = msg.Message
		}

		replyID, replyText, replySender := quoteOf(msg.Message)
		replySender = phoneKey(client, replySender)
		previewTitle, previewURL := linkPreviewOf(msg.Message)
		incoming := IncomingMessage{
			ReplyID:     replyID,
			ReplyText:   replyText,
			ReplySender: replySender,
			Sender:      senderKey(msg.Info),
			PushName:    msg.Info.PushName,
			Chat:        chatKey(msg.Info),
			Text:        text,
			Time:        msg.Info.Timestamp,
			IsGroup:     msg.Info.IsGroup,
			FromMe:      msg.Info.IsFromMe,
			ID:          string(msg.Info.ID),
			MediaType:   mediaType,
			MediaName:   mediaName,
			Raw:         raw,

			Forwarded:    IsForwarded(msg.Message),
			PreviewTitle: previewTitle,
			PreviewURL:   previewURL,
		}

		select {
		case ch <- incoming:
		default:
		}
	})
	return ch
}

// ListenCalls registers an event handler for incoming call events and streams
// them on the returned channel.
func ListenCalls(client *whatsmeow.Client) <-chan CallEvent {
	ch := make(chan CallEvent, 10)
	client.AddEventHandler(func(evt interface{}) {
		switch evt := evt.(type) {
		case *events.CallOffer:
			caller := evt.CallCreatorAlt
			if caller.IsEmpty() {
				caller = evt.CallCreator
			}
			isVideo := false
			if evt.Data != nil {
				if evt.Data.AttrGetter().String("media") == "video" {
					isVideo = true
				}
				for _, child := range evt.Data.GetChildren() {
					if child.Tag == "video" {
						isVideo = true
					}
				}
			}
			select {
			case ch <- CallEvent{
				Type:     "offer",
				CallID:   evt.CallID,
				From:     evt.From.String(),
				Caller:   caller.User,
				IsGroup:  !evt.GroupJID.IsEmpty(),
				IsVideo:  isVideo,
				GroupJID: evt.GroupJID.String(),
				Time:     evt.Timestamp,
			}:
			default:
			}

		case *events.CallOfferNotice:
			caller := evt.CallCreatorAlt
			if caller.IsEmpty() {
				caller = evt.CallCreator
			}
			from := evt.From.String()
			if from == "" {
				from = evt.GroupJID.String()
			}
			select {
			case ch <- CallEvent{
				Type:     "offer",
				CallID:   evt.CallID,
				From:     from,
				Caller:   caller.User,
				IsGroup:  true,
				IsVideo:  evt.Media == "video",
				GroupJID: evt.GroupJID.String(),
				Time:     evt.Timestamp,
			}:
			default:
			}

		case *events.CallTerminate:
			select {
			case ch <- CallEvent{Type: "end", CallID: evt.CallID, Time: evt.Timestamp}:
			default:
			}

		case *events.CallReject:
			select {
			case ch <- CallEvent{Type: "end", CallID: evt.CallID, Time: evt.Timestamp}:
			default:
			}

		case *events.CallAccept:
			select {
			case ch <- CallEvent{Type: "answered", CallID: evt.CallID, Time: evt.Timestamp}:
			default:
			}
		}
	})
	return ch
}

var (
	logOnce sync.Once
	logOut  io.Writer = io.Discard
)

// waLogger writes whatsmeow diagnostics to whatsapp.log so they do not corrupt
// the terminal UI. If the file cannot be opened, logs are discarded.
func waLogger(module string) waLog.Logger {
	logOnce.Do(func() {
		file, err := os.OpenFile("whatsapp.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			logOut = file
		}
	})
	return waLog.Zerolog(zerolog.New(logOut).With().Timestamp().Str("module", module).Logger())
}

// Connect initializes and connects to WhatsApp, returning a client instance.
func Connect(dbPath string) *whatsmeow.Client {
	container, err := sqlstore.New(context.Background(), "sqlite", dbPath, waLogger("DB"))
	if err != nil {
		log.Fatalf("❌ Database error: %v", err)
	}

	device, err := container.GetFirstDevice(context.Background())
	if err != nil {
		log.Fatalf("❌ No device found: %v", err)
	}

	client := whatsmeow.NewClient(device, waLogger("Client"))
	EnableProgress(client)

	if client.Store.ID == nil {
		qrChan, _ := client.GetQRChannel(context.Background())
		err := client.Connect()
		if err != nil {
			log.Fatalf("❌ Failed to connect: %v", err)
		}
		timeout := time.After(60 * time.Second)
		for {
			select {
			case evt, ok := <-qrChan:
				if !ok {
					log.Fatalf("❌ QR channel closed unexpectedly")
				}
				if evt.Event == "code" {
					qr, err := qrcode.New(evt.Code, qrcode.Medium)
					if err != nil {
						log.Fatalf("❌ QR code generation failed: %v", err)
					}
					fmt.Println("\n📲 Scan this QR code in your WhatsApp app:")
					fmt.Println(qr.ToSmallString(false))
				} else if evt.Event == "success" {
					fmt.Println("✅ QR code scanned successfully!")
					return client
				}
			case <-timeout:
				log.Fatalf("❌ QR code scanning timed out after 60 seconds")
			}
		}
	} else {
		err := client.Connect()
		if err != nil {
			log.Fatalf("❌ Connection failed: %v", err)
		}
	}

	return client
}

// ErrNotLoggedIn means there is no saved session to connect with.
var ErrNotLoggedIn = fmt.Errorf("not logged in: run whatsapp-tui once and scan the QR code first")

// ConnectExisting connects with the saved session and waits until WhatsApp
// accepts it. Unlike Connect it never shows a QR code, so it suits scripts.
func ConnectExisting(dbPath string, timeout time.Duration) (*whatsmeow.Client, error) {
	ctx := context.Background()
	container, err := sqlstore.New(ctx, "sqlite", dbPath, waLogger("DB"))
	if err != nil {
		return nil, fmt.Errorf("could not open session: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not read session: %w", err)
	}
	if device.ID == nil {
		return nil, ErrNotLoggedIn
	}

	client := whatsmeow.NewClient(device, waLogger("Client"))
	EnableProgress(client)
	ready := make(chan error, 1)
	handler := client.AddEventHandler(func(evt any) {
		var result error
		switch evt := evt.(type) {
		case *events.Connected:
		case *events.LoggedOut:
			result = fmt.Errorf("this device was logged out of WhatsApp: run whatsapp-tui and scan the QR code again")
		case *events.ConnectFailure:
			result = fmt.Errorf("WhatsApp refused the connection: %s", evt.Reason)
		case *events.StreamReplaced:
			result = fmt.Errorf("the session is in use by another whatsapp-tui")
		default:
			return
		}
		select {
		case ready <- result:
		default:
		}
	})
	defer client.RemoveEventHandler(handler)

	if err := client.Connect(); err != nil {
		return nil, fmt.Errorf("could not connect: %w", err)
	}
	select {
	case err := <-ready:
		if err != nil {
			client.Disconnect()
			return nil, err
		}
		return client, nil
	case <-time.After(timeout):
		client.Disconnect()
		return nil, fmt.Errorf("timed out connecting to WhatsApp; check your internet connection")
	}
}

// OpenOffline loads the saved session without connecting, to read local
// data such as contact names. It returns nil when there is no session.
func OpenOffline(dbPath string) *whatsmeow.Client {
	ctx := context.Background()
	container, err := sqlstore.New(ctx, "sqlite", dbPath, waLog.Noop)
	if err != nil {
		return nil
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil || device.ID == nil {
		return nil
	}
	return whatsmeow.NewClient(device, waLog.Noop)
}

// phoneKey turns a LID key ("123…@lid") into the phone number whatsmeow has
// mapped it to, so quotes of our own messages read "You" and quotes in groups
// show names. Our own LID is matched directly. Other keys, and LIDs with no
// known number, are returned unchanged.
func phoneKey(client *whatsmeow.Client, key string) string {
	if !strings.HasSuffix(key, "@"+types.HiddenUserServer) || client == nil || client.Store == nil {
		return key
	}
	jid, err := types.ParseJID(key)
	if err != nil {
		return key
	}
	jid = jid.ToNonAD()
	if client.Store.ID != nil && !client.Store.LID.IsEmpty() && jid.User == client.Store.LID.User {
		return client.Store.ID.User
	}
	if client.Store.LIDs == nil {
		return key
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if pn, err := client.Store.LIDs.GetPNForLID(ctx, jid); err == nil && !pn.IsEmpty() {
		return pn.User
	}
	return key
}
