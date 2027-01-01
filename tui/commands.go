package tui

// Slash commands replace the old Ctrl shortcuts for app actions. Editing keys
// (Ctrl+C, Ctrl+U, arrows, Tab, Enter and Esc) stay as they are; everything
// that used to open a picker or start work is typed into the composer or a
// search box as a command instead.

import (
	"os"
	"strings"

	bubbletea "github.com/charmbracelet/bubbletea"
)

// commandNames is the help order. Keep it short: the footer shows only the
// first few hints that fit, and /help prints this list in full.
var commandNames = []string{
	"/help", "/act", "/file", "/emoji", "/editor", "/voice", "/later", "/play", "/save", "/doc",
	"/react", "/name", "/new", "/delete", "/open", "/recents", "/find", "/starred", "/mute", "/unmute", "/pin", "/info", "/media", "/poll", "/paste", "/export",
}

var commandAliases = map[string]string{
	"schedule":  "later",
	"scheduled": "later",
	"record":    "voice",
	"attach":    "file",
	"emojis":    "emoji",
	"search":    "find",
	"stars":     "starred",
	"gallery":   "media",
	"actions":   "act",
	"document":  "doc",
}

// commandSummary is used by /help and by the Scheduled screen's / hint.
func commandSummary() string {
	return strings.Join(commandNames, " ")
}

// unescapeCommand lets a message start with a literal slash by doubling it.
func unescapeCommand(text string) string {
	if strings.HasPrefix(text, "//") {
		return strings.TrimPrefix(text, "/")
	}
	return text
}

// parseSlashCommand recognises a command line. A double slash escapes a
// literal message, so "//help" can still be sent as text.
func parseSlashCommand(raw string) (name, args string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "", "", false
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "", "", false
	}
	name = strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	if alias, found := commandAliases[name]; found {
		name = alias
	}
	known := false
	for _, candidate := range commandNames {
		if "/"+name == candidate {
			known = true
			break
		}
	}
	if !known {
		return "", "", false
	}
	return name, strings.TrimSpace(strings.TrimPrefix(raw, fields[0])), true
}

// commandText turns the active input into the text the command parser sees.
func (m Model) commandText() string {
	switch m.step {
	case 0:
		return m.searchQuery
	case 1:
		return strings.Join(m.messageLines, "\n")
	case 3:
		return m.chatSearch
	}
	return ""
}

// clearCommandInput empties the box the command was typed into. Command
// handlers rebuild it when they need to carry text forward, as /later does.
func (m *Model) clearCommandInput() {
	switch m.step {
	case 0:
		m.searchQuery = ""
		m.filterContacts()
		m.selected = 0
		m.scrollOffset = 0
		m.addRowSelected = false
	case 1:
		m.messageLines = []string{""}
		m.currentLine, m.cursorPos = 0, 0
	case 3:
		m.stopChatSearch()
	}
}

// runCommand dispatches a slash command from the composer or a search box.
// It returns true only when the line was a recognised command.
func (m *Model) runCommand(raw string) (bubbletea.Cmd, bool) {
	name, args, ok := parseSlashCommand(raw)
	if !ok {
		return nil, false
	}

	switch name {
	case "help":
		m.clearCommandInput()
		m.openHelp()
	case "act":
		m.clearCommandInput()
		return m.commandAct(), true
	case "file":
		m.clearCommandInput()
		return m.commandFile(args), true
	case "emoji":
		m.clearCommandInput()
		if m.requireChat("emoji") {
			m.openEmojiPicker(false)
		}
		return nil, true
	case "editor":
		m.clearCommandInput()
		return m.commandEditor(args), true
	case "voice":
		m.clearCommandInput()
		return m.commandVoice(), true
	case "later":
		m.clearCommandInput()
		return m.commandLater(args), true
	case "play":
		m.clearCommandInput()
		return m.commandPlay(), true
	case "save":
		m.clearCommandInput()
		return m.commandSave(), true
	case "doc":
		m.clearCommandInput()
		return m.commandDoc(), true
	case "react":
		m.clearCommandInput()
		return m.commandReact(), true
	case "name":
		m.clearCommandInput()
		return m.commandName(), true
	case "new":
		return m.commandNew(args), true
	case "delete":
		m.clearCommandInput()
		return m.commandDelete(), true
	case "open":
		m.clearCommandInput()
		return m.commandOpen(), true
	case "recents":
		m.clearCommandInput()
		return m.commandRecents(), true
	case "find":
		m.clearCommandInput()
		return m.commandFind(args), true
	case "starred":
		m.clearCommandInput()
		return m.commandStarred(), true
	case "mute":
		m.clearCommandInput()
		return m.commandMute(args), true
	case "unmute":
		m.clearCommandInput()
		return m.commandMute("off"), true
	case "pin":
		m.clearCommandInput()
		return m.commandPin(), true
	case "media":
		m.clearCommandInput()
		return m.commandMedia(), true
	case "info":
		m.clearCommandInput()
		return m.commandInfo(), true
	case "poll":
		m.clearCommandInput()
		return m.commandPoll(args), true
	case "paste":
		m.clearCommandInput()
		return m.commandPaste(), true
	case "export":
		m.clearCommandInput()
		return m.commandExport(args), true
	}
	return nil, true
}

// requireChat keeps screen-specific commands from firing in a search box.
func (m *Model) requireChat(name string) bool {
	if m.step == 1 {
		return true
	}
	m.statusMessage = "/" + name + " works in a chat"
	return false
}

func (m *Model) commandAct() bubbletea.Cmd {
	if !m.requireChat("act") {
		return nil
	}
	if len(m.chatMessages) == 0 {
		m.statusMessage = "No message to reply to"
		return nil
	}
	m.acting = true
	m.confirmDelete = false
	m.reactionTarget = len(m.chatMessages) - 1
	m.reactionScroll = m.chatScroll
	m.statusMessage = ""
	return nil
}

func (m *Model) commandReact() bubbletea.Cmd {
	if !m.requireChat("react") {
		return nil
	}
	if len(m.chatMessages) == 0 {
		m.statusMessage = "No message to react to"
		return nil
	}
	m.reacting = true
	m.reactionTarget = len(m.chatMessages) - 1
	m.reactionScroll = m.chatScroll
	m.statusMessage = ""
	return nil
}

func (m *Model) commandFile(args string) bubbletea.Cmd {
	if !m.requireChat("file") {
		return nil
	}
	if m.isSending || m.isUploading {
		m.statusMessage = "Please wait for the current send to finish"
		return nil
	}
	wasBottom := m.chatScroll >= m.maxChatScroll()
	if args == "" {
		return m.openFilePicker(m.pickerStartDir())
	}
	// A folder opens the picker there; a file is sent straight away.
	if dir, err := expandLocalPath(args, ""); err == nil {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return m.openFilePicker(dir)
		}
	}
	path, err := resolveLocalPath(args)
	if err != nil {
		m.statusMessage = "❌ " + err.Error()
		return nil
	}
	m.stageFiles([]string{path})
	if !wasBottom {
		m.chatScroll = min(m.chatScroll, m.maxChatScroll())
	}
	return nil
}

func (m *Model) commandVoice() bubbletea.Cmd {
	if !m.requireChat("voice") {
		return nil
	}
	wasBottom := m.chatScroll >= m.maxChatScroll()
	cmd := m.startRecording()
	if wasBottom {
		m.chatScroll = m.maxChatScroll()
	}
	return cmd
}

func (m *Model) commandLater(args string) bubbletea.Cmd {
	if args == "" {
		m.openScheduledScreen()
		return nil
	}
	if !m.requireChat("later") {
		return nil
	}
	if m.editing != nil {
		m.statusMessage = "Finish or cancel the edit first"
		return nil
	}
	wasBottom := m.chatScroll >= m.maxChatScroll()
	m.messageLines = strings.Split(args, "\n")
	m.currentLine, m.cursorPos = 0, 0
	m.whenPrompt, m.whenInput, m.reschedID = true, "", 0
	m.replyTo = nil
	m.statusMessage = ""
	m.keepChatBottom(wasBottom)
	return nil
}

func (m *Model) commandPlay() bubbletea.Cmd {
	if !m.requireChat("play") {
		return nil
	}
	if m.player != nil || m.playingID != "" {
		m.stopPlayback()
		m.statusMessage = "Playback stopped"
		return nil
	}
	m.startChoosingAudio()
	return nil
}

func (m *Model) commandSave() bubbletea.Cmd {
	if !m.requireChat("save") {
		return nil
	}
	return m.saveSelectedMedia()
}

func (m *Model) commandName() bubbletea.Cmd {
	switch m.step {
	case 0:
		if !m.addContactSelected() && m.selected < len(m.filteredContacts) {
			m.openEditContactForm(m.filteredContacts[m.selected].Number)
		}
	case 1:
		if !m.attaching && !m.selecting() && !m.savingMedia {
			wasBottom := m.chatScroll >= m.maxChatScroll()
			m.openEditContactForm(m.activeChat)
			m.keepChatBottom(wasBottom)
		}
	case 3:
		if len(m.chatList) > 0 && m.convSelected < len(m.chatList) {
			m.openEditContactForm(m.chatList[m.convSelected].ChatJID)
		}
	default:
		m.statusMessage = "/name works on Contacts, Chats or a chat"
	}
	return nil
}

func (m *Model) commandNew(args string) bubbletea.Cmd {
	if args != "" {
		m.searchQuery = args
		m.filterContacts()
		m.adjustSelection()
	}
	m.openNewContactForm()
	m.searchQuery = ""
	m.filterContacts()
	m.adjustSelection()
	return nil
}

func (m *Model) commandDelete() bubbletea.Cmd {
	if m.step != 0 {
		m.statusMessage = "/delete works on the Contacts screen"
		return nil
	}
	if !m.addContactSelected() && m.selected < len(m.filteredContacts) {
		m.openDeleteContactForm(m.filteredContacts[m.selected])
	}
	return nil
}

func (m *Model) commandOpen() bubbletea.Cmd {
	number, err := m.whatsappNumber()
	if err != nil {
		m.statusMessage = "❌ " + err.Error()
		return nil
	}
	m.statusMessage = "Opening WhatsApp chat..."
	return openWhatsAppCmd(number)
}

func (m *Model) commandRecents() bubbletea.Cmd {
	m.stopChatSearch()
	m.showArchived = false
	m.refreshConversations()
	m.step = 3
	m.convSelected, m.convScroll = 0, 0
	m.statusMessage = ""
	return nil
}
