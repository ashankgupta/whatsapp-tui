package tui

import (
	"whatsapp-tui/contacts"
	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	"go.mau.fi/whatsmeow"
)

// NewModel creates a new TUI model with the given contacts (and the file they
// are saved to), WhatsApp client, event streams and persistent history store.
func NewModel(contactsPath string, contacts []contacts.Contact, client *whatsmeow.Client, incoming <-chan whatsapp.IncomingMessage, incomingCalls <-chan whatsapp.CallEvent, archiveEvents <-chan whatsapp.ArchiveEvent, readEvents <-chan whatsapp.ReadEvent, nameEvents <-chan whatsapp.NameUpdate, store *history.Store, unreadPath string) *Model {
	m := &Model{
		contactsPath:     contactsPath,
		unreadPath:       unreadPath,
		peopleNames:      make(map[string]string),
		groupNames:       make(map[string]string),
		nameEvents:       nameEvents,
		contacts:         contacts,
		filteredContacts: contacts,
		selected:         0,
		messageLines:     []string{""},
		searchQuery:      "",
		step:             0,
		client:           client,
		store:            store,
		statusMessage:    "",
		isSending:        false,
		windowHeight:     10,
		terminalHeight:   24,
		scrollOffset:     0,
		terminalWidth:    80,
		currentLine:      0,
		incoming:         incoming,
		incomingCalls:    incomingCalls,
		archiveEvents:    archiveEvents,
		readEvents:       readEvents,
		drafts:           loadDrafts(store),
		archived:         make(map[string]bool),
		settings:         make(map[string]whatsapp.ChatSettings),
		unread:           loadUnread(unreadPath),
		imagePreviews:    make(map[string]string),
		imagePreviewErrs: make(map[string]string),
		sixels:           make(map[int]*sixelImage),
		sixelNextID:      new(int),
		mediaPending:     make(map[string]bool),
		mediaErrors:      make(map[string]string),
	}

	m.refreshConversations()
	m.reloadScheduled()

	return m
}

// WithEvents adds the optional event streams: mute/pin/star changes and
// delivery/read receipts. Call it before the program starts.
func (m *Model) WithEvents(settings <-chan whatsapp.SettingsEvent, receipts <-chan whatsapp.ReceiptEvent) *Model {
	m.settingsEvents = settings
	m.receiptEvents = receipts
	return m
}
