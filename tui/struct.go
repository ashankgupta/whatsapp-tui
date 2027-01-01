package tui

import (
	"time"

	"whatsapp-tui/audio"
	"whatsapp-tui/contacts"
	"whatsapp-tui/history"
	"whatsapp-tui/whatsapp"

	"go.mau.fi/whatsmeow"
)

// Model represents the state of the TUI application.
type Model struct {
	contacts           []contacts.Contact
	contactsPath       string
	form               *contactForm      // open contact dialog, if any
	peopleNames        map[string]string // names WhatsApp knows for people
	groupNames         map[string]string // group and channel titles
	nameEvents         <-chan whatsapp.NameUpdate
	namesReloadPending bool
	filteredContacts   []contacts.Contact
	selected           int
	messageLines       []string
	searchQuery        string
	step               int
	client             *whatsmeow.Client
	store              *history.Store
	statusMessage      string
	isSending          bool
	windowHeight       int
	terminalHeight     int
	scrollOffset       int
	terminalWidth      int
	currentLine        int
	cursorPos          int
	incoming           <-chan whatsapp.IncomingMessage
	incomingCalls      <-chan whatsapp.CallEvent
	archiveEvents      <-chan whatsapp.ArchiveEvent
	readEvents         <-chan whatsapp.ReadEvent
	settingsEvents     <-chan whatsapp.SettingsEvent
	receiptEvents      <-chan whatsapp.ReceiptEvent
	mention            mentionState                     // @mention suggestions in groups
	drafts             map[string]history.Draft         // unsent text per chat, saved in history.db
	draftMentions      map[string]string                // "@Name" in the draft → member JID
	imageQueue         []history.Message                // images still to download for the open chat
	backfilling        map[string]bool                  // WaIDs being downloaded by the queue (quiet status)
	pendingFiles       []string                         // chosen files waiting for a caption (Enter sends)
	batchSent          int                              // files sent so far in a multi-file send
	batchFailed        []string                         // names that failed in a multi-file send
	help               *helpState                       // /help card over the screen
	slash              slashState                       // command suggestions while typing "/" in a chat
	gallery            *gallery                         // /media: photos, videos, documents and audio of the chat
	forward            *forwardChooser                  // /act f: choose chats to forward to
	info               *infoCard                        // /info or message info card over the chat body
	groups             map[string]whatsapp.Group        // group details by chat, for /info and @mentions
	settings           map[string]whatsapp.ChatSettings // mute and pin, cached per chat
	isSyncing          bool                             // a mute or pin change is being sent
	archived           map[string]bool                  // cached archive state per chat
	showArchived       bool
	addRowSelected     bool   // "New contact" row at the top of the contacts list
	chatSearching      bool   // typing into the recent chats search box
	chatSearch         string // recent chats search query
	archivedCount      int
	isArchiving        bool
	activeCall         *whatsapp.CallEvent
	activeChat         string
	chatMessages       []history.Message
	chatScroll         int
	conversations      []history.Conversation
	chatList           []history.Conversation // conversations shown in the recent chats view
	convSelected       int
	convScroll         int
	unread             map[string]int
	unreadPath         string // persisted so the desktop bar can show the total
	returnStep         int
	reacting           bool
	reactionTarget     int
	reactionScroll     int
	acting             bool             // picking a message to reply to, copy, edit or delete
	confirmDelete      bool             // waiting for y/n to delete the selected message
	replyTo            *history.Message // message the next send replies to
	editing            *history.Message // own message being edited in the input box
	attaching          bool
	attachInput        string       // /file picker filter, or a typed path
	filePick           *filePicker  // /file folder browser
	pickFocus          string       // entry to select when the next listing arrives
	lastPickDir        string       // folder the picker reopens in
	emojiPick          *emojiPicker // emoji picker (Ctrl+E, /emoji, + in /react)
	recentEmoji        []string     // Recent tab, newest first
	recentLoaded       bool
	transfers          map[int64]*transferState // uploads/downloads with a progress bar

	// /find and /starred: matching message indices, newest last.
	finding          bool
	findQuery        string
	findNoun         string
	findMatches      []int
	findPos          int
	findScroll       int
	isUploading      bool
	isSavingMedia    bool
	savingMedia      bool
	saveTarget       int
	saveScroll       int
	docChoice        *documentChoice // document action chooser
	openAfterSave    bool            // saved document should be opened next
	openingFile      bool            // system file opener is running
	imagePreviews    map[string]string
	imagePreviewErrs map[string]string
	sixels           map[int]*sixelImage
	sixelNextID      *int
	mediaPending     map[string]bool
	mediaErrors      map[string]string
	recorder         *audio.Recorder // voice message being recorded
	player           *audio.Player   // voice message being played
	playingID        string          // WhatsApp ID of the message being played
	playingLength    time.Duration
	playingVideo     bool // the player is showing a video window
	choosingAudio    bool // picking a voice message to play
	audioTarget      int
	audioScroll      int
	statusSeq        int                 // bumped on every notification change
	chatScheduled    []history.Scheduled // pending scheduled messages in the open chat
	scheduledList    []history.Scheduled // everything on the Scheduled screen
	schedSelected    int
	schedScroll      int
	schedReturn      int    // screen to go back to from Scheduled
	whenPrompt       bool   // asking when to send
	whenInput        string // what was typed at "Send at:"
	reschedID        int64  // scheduled message getting a new time (0: a new one)
	schedBusy        bool   // a check for due messages is running
}
