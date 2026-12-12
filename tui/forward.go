package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"whatsapp-tui/history"

	bubbletea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// /act f forwards a message. A chat chooser (recent chats, then saved
// contacts) is drawn in place of the chat body like the file picker, so it
// adds no chrome rows. Space marks up to maxForward chats; Enter sends to
// the marked chats, or to the highlighted one when none are marked.
//
// Text goes out as an ExtendedTextMessage marked forwarded. Received media
// is re-sent from its original message (same media keys, nothing to
// download or upload); our own media is uploaded again from the cached copy.

const (
	maxForward          = 5 // WhatsApp's own limit for one forward
	forwardChromeLines  = 3 // title, search, blank
	forwardingScoreOnce = 1
)

type forwardChooser struct {
	msg    history.Message
	query  string
	cursor int
	scroll int
	marked []string // chat keys, in the order they were marked
}

type forwardResult struct {
	sent []history.Message // one per chat that accepted it
	errs []string          // "Name: error"
}

// forwardCandidates lists chats to forward to: recent chats first (archived
// too), then saved contacts without a conversation, filtered by the query.
func (m *Model) forwardCandidates() []string {
	query := strings.ToLower(strings.TrimSpace(m.forward.query))
	seen := map[string]bool{}
	var out []string
	add := func(chat string) {
		if chat == "" || seen[chat] || chat == "status@broadcast" || strings.HasSuffix(chat, "@newsletter") {
			return
		}
		seen[chat] = true
		if query == "" || m.chatMatches(chat, query) {
			out = append(out, chat)
		}
	}
	for _, c := range m.conversations {
		add(c.ChatJID)
	}
	for _, c := range m.contacts {
		add(c.Number)
	}
	return out
}

// startForward opens the chooser for message i.
func (m *Model) startForward(i int) {
	msg := m.chatMessages[i]
	switch {
	case msg.Text == history.DeletedText:
		m.statusMessage = "⚠️ Deleted messages can't be forwarded"
		return
	case msg.MediaType != "" && len(msg.MediaRaw) == 0 && !fileExists(msg.MediaPath):
		m.statusMessage = "⚠️ This file isn't on this device any more, so it can't be forwarded"
		return
	case msg.MediaType == "" && strings.TrimSpace(msg.Text) == "":
		m.statusMessage = "⚠️ There is nothing to forward in this message"
		return
	}
	m.acting, m.reacting = false, false
	m.forward = &forwardChooser{msg: msg}
	m.statusMessage = ""
}

func (m *Model) closeForward() {
	m.forward = nil
	m.chatScroll = m.maxChatScroll()
}

func (m *Model) forwardRows() int {
	return max(1, m.chatLineBudget()-forwardChromeLines)
}

func (m *Model) forwardKeepCursor(n int) {
	f := m.forward
	f.cursor = max(0, min(f.cursor, n-1))
	rows := m.forwardRows()
	if f.cursor < f.scroll {
		f.scroll = f.cursor
	}
	if f.cursor >= f.scroll+rows {
		f.scroll = f.cursor - rows + 1
	}
	f.scroll = max(0, min(f.scroll, max(0, n-rows)))
}

func (f *forwardChooser) isMarked(chat string) bool {
	for _, c := range f.marked {
		if c == chat {
			return true
		}
	}
	return false
}

func (f *forwardChooser) toggle(chat string) bool {
	for i, c := range f.marked {
		if c == chat {
			f.marked = append(f.marked[:i], f.marked[i+1:]...)
			return true
		}
	}
	if len(f.marked) >= maxForward {
		return false
	}
	f.marked = append(f.marked, chat)
	return true
}

func (m *Model) handleForwardKey(msg bubbletea.KeyMsg) bubbletea.Cmd {
	f := m.forward
	list := m.forwardCandidates()
	switch msg.Type {
	case bubbletea.KeyEsc:
		m.closeForward()
		m.statusMessage = "Forward cancelled"
		return nil
	case bubbletea.KeyUp:
		f.cursor--
	case bubbletea.KeyDown:
		f.cursor++
	case bubbletea.KeyPgUp:
		f.cursor -= m.forwardRows()
	case bubbletea.KeyPgDown:
		f.cursor += m.forwardRows()
	case bubbletea.KeyHome:
		f.cursor = 0
	case bubbletea.KeyEnd:
		f.cursor = len(list) - 1
	case bubbletea.KeyBackspace:
		if f.query != "" {
			f.query = dropLastGrapheme(f.query)
			f.cursor, f.scroll = 0, 0
		}
	case bubbletea.KeyCtrlU:
		f.query, f.cursor, f.scroll = "", 0, 0
	case bubbletea.KeySpace, bubbletea.KeyTab:
		if f.cursor < len(list) && !f.toggle(list[f.cursor]) {
			m.statusMessage = fmt.Sprintf("⚠️ You can forward to up to %d chats at once", maxForward)
		}
		if msg.Type == bubbletea.KeySpace && f.cursor < len(list) {
			f.cursor++ // like WhatsApp's checklist: mark and move on
		}
	case bubbletea.KeyEnter:
		targets := append([]string(nil), f.marked...)
		if len(targets) == 0 && f.cursor < len(list) {
			targets = []string{list[f.cursor]}
		}
		if len(targets) == 0 {
			return nil
		}
		return m.sendForward(f.msg, targets)
	case bubbletea.KeyRunes:
		f.query += typedText(msg.Runes)
		f.cursor, f.scroll = 0, 0
	}
	m.forwardKeepCursor(len(m.forwardCandidates()))
	return nil
}

// sendForward starts the forward and closes the chooser.
func (m *Model) sendForward(msg history.Message, targets []string) bubbletea.Cmd {
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = m.chatName(t)
	}
	m.closeForward()
	m.isSending = true
	m.statusMessage = "Forwarding to " + strings.Join(names, ", ") + "..."
	client := m.client
	work := func(ctx context.Context) bubbletea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		var res forwardResult
		for i, chat := range targets {
			rec, err := forwardTo(ctx, client, chat, msg)
			if err != nil {
				res.errs = append(res.errs, names[i]+": "+err.Error())
				continue
			}
			res.sent = append(res.sent, rec)
		}
		return res
	}
	if msg.MediaType != "" && len(msg.MediaRaw) == 0 {
		return trackTransfer("Uploading", transferName(msg), work)
	}
	return func() bubbletea.Msg { return work(context.Background()) }
}

// forwardContext marks a message as forwarded, dropping any reply quote.
func forwardContext() *waE2E.ContextInfo {
	return &waE2E.ContextInfo{IsForwarded: proto.Bool(true), ForwardingScore: proto.Uint32(forwardingScoreOnce)}
}

// forwardTo sends one forwarded copy and returns its history record.
func forwardTo(ctx context.Context, client *whatsmeow.Client, chat string, msg history.Message) (history.Message, error) {
	rec := history.Message{
		ChatJID: chat, FromMe: true, Text: msg.Text, Forwarded: true,
		MediaType: msg.MediaType, MediaPath: msg.MediaPath, MediaName: msg.MediaName,
		PreviewTitle: msg.PreviewTitle, PreviewURL: msg.PreviewURL,
	}
	if client == nil {
		return rec, fmt.Errorf("not connected")
	}
	recipient, err := chatRecipient(chat)
	if err != nil {
		return rec, err
	}

	var out *waE2E.Message
	switch {
	case msg.MediaType == "":
		out = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(msg.Text), ContextInfo: forwardContext(),
		}}
		if msg.PreviewTitle != "" {
			out.ExtendedTextMessage.Title = proto.String(msg.PreviewTitle)
			out.ExtendedTextMessage.MatchedText = proto.String(msg.PreviewURL)
		}
	case len(msg.MediaRaw) > 0:
		var raw waE2E.Message
		if err := proto.Unmarshal(msg.MediaRaw, &raw); err != nil {
			return rec, fmt.Errorf("could not read the original message: %w", err)
		}
		if out = forwardableMedia(&raw); out == nil {
			return rec, fmt.Errorf("this kind of message can't be forwarded")
		}
		rec.MediaRaw = msg.MediaRaw
	default:
		// Our own media: upload the cached copy again.
		caption := ""
		if msg.MediaType == "image" || msg.MediaType == "document" {
			caption = strings.TrimSpace(stripLegacyMediaPrefix(msg.Text))
			if strings.HasPrefix(caption, "[") {
				caption = "" // a generated label, not a caption
			}
		}
		res := sendFileAs(ctx, client, chat, msg.MediaPath, caption, "", forwardContext())
		if res.err != nil {
			return rec, res.err
		}
		rec.WaID, rec.Timestamp = res.msgID, res.time
		rec.Text, rec.MediaType, rec.MediaPath, rec.MediaName = res.text, res.mediaType, res.mediaPath, res.mediaName
		if rec.Timestamp.IsZero() {
			rec.Timestamp = time.Now()
		}
		return rec, nil
	}

	resp, err := client.SendMessage(ctx, recipient, out)
	if err != nil {
		return rec, err
	}
	rec.WaID, rec.Timestamp = string(resp.ID), resp.Timestamp
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now()
	}
	return rec, nil
}

// forwardableMedia copies the media part of a received message, marked as
// forwarded. It returns nil for kinds that have no media to forward.
func forwardableMedia(raw *waE2E.Message) *waE2E.Message {
	out := &waE2E.Message{}
	switch {
	case raw.GetImageMessage() != nil:
		out.ImageMessage = proto.Clone(raw.GetImageMessage()).(*waE2E.ImageMessage)
		out.ImageMessage.ContextInfo = forwardContext()
		out.ImageMessage.ViewOnce = nil
	case raw.GetVideoMessage() != nil:
		out.VideoMessage = proto.Clone(raw.GetVideoMessage()).(*waE2E.VideoMessage)
		out.VideoMessage.ContextInfo = forwardContext()
		out.VideoMessage.ViewOnce = nil
	case raw.GetAudioMessage() != nil:
		out.AudioMessage = proto.Clone(raw.GetAudioMessage()).(*waE2E.AudioMessage)
		out.AudioMessage.ContextInfo = forwardContext()
	case raw.GetDocumentMessage() != nil:
		out.DocumentMessage = proto.Clone(raw.GetDocumentMessage()).(*waE2E.DocumentMessage)
		out.DocumentMessage.ContextInfo = forwardContext()
	case raw.GetStickerMessage() != nil:
		out.StickerMessage = proto.Clone(raw.GetStickerMessage()).(*waE2E.StickerMessage)
		out.StickerMessage.ContextInfo = forwardContext()
	case raw.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage() != nil:
		out.DocumentMessage = proto.Clone(raw.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage()).(*waE2E.DocumentMessage)
		out.DocumentMessage.ContextInfo = forwardContext()
	default:
		return nil
	}
	return out
}

func (m *Model) handleForwardResult(res forwardResult) {
	m.isSending = false
	for _, rec := range res.sent {
		if m.store != nil {
			if _, err := m.store.Save(rec); err != nil {
				m.statusMessage = "⚠️ Forwarded, but could not save history: " + err.Error()
			}
		}
		if rec.ChatJID == m.activeChat {
			wasBottom := m.chatScroll >= m.maxChatScroll()
			m.chatMessages = append(m.chatMessages, rec)
			m.keepChatBottom(wasBottom)
		}
	}
	m.refreshConversations()
	if strings.HasPrefix(m.statusMessage, "⚠️ Forwarded, but") {
		return
	}
	names := make([]string, len(res.sent))
	for i, rec := range res.sent {
		names[i] = m.chatName(rec.ChatJID)
	}
	switch {
	case len(res.errs) == 0:
		m.statusMessage = "✅ Forwarded to " + strings.Join(names, ", ")
	case len(res.sent) == 0:
		m.statusMessage = "❌ Forward failed: " + strings.Join(res.errs, "; ")
	default:
		m.statusMessage = "⚠️ Forwarded to " + strings.Join(names, ", ") + ", but not to " + strings.Join(res.errs, "; ")
	}
}

// renderForwardChooser draws exactly budget rows.
func (m Model) renderForwardChooser(budget int) string {
	f := m.forward
	width := m.terminalWidth
	list := m.forwardCandidates()
	what := singleLine(f.msg.Text)
	if f.msg.MediaType != "" {
		what = singleLine(messageMediaLabel(f.msg))
	}
	title := titleStyle.Render(" Forward  ") + mutedStyle.Render(what)
	if len(f.marked) > 0 {
		title = titleStyle.Render(fmt.Sprintf(" Forward to %d of %d  ", len(f.marked), maxForward)) + mutedStyle.Render(what)
	}
	search := " " + mutedStyle.Render("To: ") + f.query + "▏"
	if f.query == "" {
		search = " " + mutedStyle.Render("To: ") + "▏" + mutedStyle.Render("type a name or number")
	}
	lines := []string{ansi.Truncate(title, width-1, "…"), ansi.Truncate(search, width-1, "…"), ""}
	if len(list) == 0 {
		lines = append(lines, mutedStyle.Render("   No chats match"))
	}
	rows := max(1, budget-forwardChromeLines)
	end := min(len(list), f.scroll+rows)
	for i := f.scroll; i < end; i++ {
		lines = append(lines, m.renderForwardRow(list[i], i == f.cursor, width))
	}
	for len(lines) < budget {
		lines = append(lines, "")
	}
	return strings.Join(lines[:budget], "\n")
}

// renderForwardRow matches the file picker's rows: marker, check, name
// with the search accented, and the number on the right.
func (m Model) renderForwardRow(chat string, selected bool, width int) string {
	bar := " "
	if selected {
		bar = selectionMarkerStyle.Render("▌")
	}
	box := mutedStyle.Render("○")
	if m.forward.isMarked(chat) {
		box = accentBoldStyle.Render("●")
	}
	meta := ""
	switch {
	case isGroupKey(chat):
		meta = "group"
	case !strings.Contains(chat, "@"):
		meta = "+" + chat
	}
	metaStyle := mutedStyle
	base := normalStyle
	if selected {
		metaStyle, base = secondaryStyle, titleStyle
	}
	right := metaStyle.Render(meta) + " "
	nameWidth := max(4, width-4-lipgloss.Width(right)-2)
	cell := styledMatch(m.chatName(chat), strings.TrimSpace(m.forward.query), base, nameWidth)
	line := padBetween(bar+" "+box+" "+cell, right, width)
	if selected {
		line = withBackground(line, colorSelected, width)
	}
	return line
}
