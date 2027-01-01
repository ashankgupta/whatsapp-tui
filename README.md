# WhatsApp TUI Messenger (Go + Bubble Tea)

[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://golang.org/)
[![CI](https://github.com/ashankgupta/whatsapp-tui/actions/workflows/ci.yml/badge.svg)](https://github.com/ashankgupta/whatsapp-tui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ashankgupta/whatsapp-tui?logo=github)](https://github.com/ashankgupta/whatsapp-tui/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)


A terminal-based WhatsApp messenger built in Go using [whatsmeow](https://github.com/tulir/whatsmeow) and the [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI framework. Send messages and files directly from your terminal to WhatsApp contacts with ease.

---

## Features

- Send messages and files from the shell or your scripts: `whatsapp-tui send me "Build finished"`
- Schedule messages to send later (`/later`, or `--at "tomorrow 9:00"`), even while the app is closed
- Real chat names from WhatsApp: names saved on your phone, group and channel titles and profile names
- Add, rename and delete contacts from inside the app; `contacts.json` is created automatically
- Familiar WhatsApp-style chat: incoming messages on the left, outgoing on the right
- Edited and deleted messages update in place; locations, polls, contacts and events show as readable transcript entries
- Inline image previews rendered with truecolor terminal blocks
- Click a document bubble to choose Download or Open, or use `/doc` from the keyboard; save other media with `/save`
- Record and send voice messages with `/voice`; play voice messages and videos with `/play` (needs [ffmpeg](https://ffmpeg.org))
- Send local files with `/file` — images are sent as photos, everything else as documents. `Tab` marks several files at once, and every send asks for an optional caption first
- Paste a screenshot or files copied in your file manager with `/paste` (Wayland `wl-paste`, X11 `xclip`, macOS and Windows built in)
- Search a chat with `/find`, and walk your starred messages with `/starred`
- Forward any message to up to 5 chats (`/act` → `f`); forwarded messages say so
- `@mentions` in groups: type `@` to pick a member; mentions you receive show names, not numbers
- Mute (`/mute`, `/mute 1w`, `/mute always`), pin (`/pin`) and star (`/act` → `s`), synced with your phone; pinned chats stay on top
- Group and chat info with `/info`; message info (who received and read it) with `/act` → `i`
- Create polls: `/poll Lunch? | Pizza | Sushi` (`-m` first for several answers)
- Link previews: a link you send gets its page title, like on the phone (`WHATSAPP_TUI_LINK_PREVIEWS=off` turns this off)
- Media gallery with `/media`: every photo, video and sticker in a chat as a thumbnail grid, plus documents and audio as lists; `Enter` opens, `d` downloads, `g` shows the message in the chat
- Export a chat to `downloads/` as Markdown with `/export`, or plain text with `/export txt`
- Live progress bar for uploads and downloads: MB done of total, percent, speed and time left
- Message reactions — see counts inline with each entry and react to any message with `/react`
- Emoji picker like WhatsApp's — `Ctrl+E` or `/emoji`: category tabs, Recent, search by name, mouse clicks; `+` in `/react` reacts with any emoji
- Reply, copy, edit and delete — `/act` picks a message to reply to (quoted above your text), copy, edit your own text messages (within 20 minutes) or delete your own for everyone. Copy uses `wl-copy` on Wayland or `xclip`/`xsel` on X11 (macOS and Windows use their built-in commands)
- Incoming WhatsApp call alerts with reject (`Ctrl+D`)
- Open a direct chat in WhatsApp desktop/web with `/open`
- Persistent chat history stored locally in `history.db`
- Full session persistence in `session.db` (no re-scan after first login)
- Full-width dark chat UI: slate bars, teal accents, rounded bubbles, bright-green unread badges and a rounded composer, with recent chats one `Tab` away
- Smooth terminal UI with keyboard navigation
- Live incoming messages and unread counts (`Tab` to open chats, `/` to search them)
- Archived chats stay hidden and quiet, synced with your phone — archive or unarchive with `a`, view them with `v`
- QR-based login (session saved locally)
- Written entirely in Go (no browser or Node.js required)

---

## Screenshots

### Contacts
![Contact list with coloured avatars and bright-green unread badges](assets/contacts.png)

### Chat
![Dark WhatsApp-style chat with incoming and outgoing bubbles](assets/chat.png)

### Message actions
![Highlighted message bubble in the action picker](assets/actions.png)

*Screenshots are synthetic renders from the fixtures in `tui/testdata/captures/`; they contain no account or chat data.*

---


Runs on Linux, macOS, Windows and FreeBSD (x86_64 and arm64). Inline previews use truecolor ANSI blocks and look best in a modern terminal (Ghostty, Kitty, WezTerm, Alacritty, etc.).


## Installation

### Download a release (recommended)

Grab the archive for your platform from the [latest release](https://github.com/ashankgupta/whatsapp-tui/releases/latest):

| OS | File |
| --- | --- |
| Linux | `whatsapp-tui_<version>_Linux_x86_64.tar.gz` / `_arm64.tar.gz` |
| macOS | `whatsapp-tui_<version>_macOS_x86_64.tar.gz` (Intel) / `_arm64.tar.gz` (Apple Silicon) |
| Windows | `whatsapp-tui_<version>_Windows_x86_64.zip` / `_arm64.zip` |
| FreeBSD | `whatsapp-tui_<version>_Freebsd_x86_64.tar.gz` |

Linux packages are also available (`.deb`, `.rpm`, `.apk`, Arch `.pkg.tar.zst`):

```bash
sudo dpkg -i whatsapp-tui_<version>_amd64.deb   # Debian/Ubuntu
sudo rpm -i whatsapp-tui-<version>.x86_64.rpm   # Fedora/RHEL
```

On macOS, unsigned binaries are quarantined by Gatekeeper. Clear the flag once after extracting:

```bash
xattr -d com.apple.quarantine ./whatsapp-tui
```

Check your download against `checksums.txt` from the release:

```bash
sha256sum --ignore-missing -c checksums.txt
```

### Build from source

```bash
git clone https://github.com/ashankgupta/whatsapp-tui.git
cd whatsapp-tui
go build -o whatsapp-tui .
./whatsapp-tui
```

With `make` installed, `make run` builds and starts the app in one step (`make help` lists the other targets, such as `make windows` for a Windows `.exe`).

No C compiler is needed — SQLite is a pure-Go driver, so `CGO_ENABLED=0` builds work on every platform. Run `whatsapp-tui --version` to see the installed version.

### Contacts

You don't need to set anything up. On first run the app creates an empty `contacts.json` next to it, and chats show the names WhatsApp already knows: the names saved on your phone, group and channel titles, and people's own profile names (shown with `~`, like in WhatsApp).

Manage contacts from inside the app:

- **Contacts screen:** select **+ New contact** at the top of the list, or type `/new` to add someone by number with country code and a name. `/name` renames the selected contact and `/delete` removes it. Typing a number in the search box first fills it in for you.
- **Recent chats:** `s` saves the selected chat as a contact, prefilled with its WhatsApp name.
- **Chat:** `/name` saves or renames the person you're talking to.

A name you save always takes priority over the WhatsApp name. Contacts are stored in `contacts.json` in this format, if you prefer to edit it by hand:

```json
[
  { "name": "Alice", "number": "919876543210" }
]
```

Numbers are in international format without `+` (e.g. `919876543210` for India). The app accepts `+`, spaces and dashes when you type a number and cleans them up for you.

## QR Code Login

#### 1. On first run, a QR code appears in your terminal.

#### 2. Open WhatsApp → Linked Devices → Link a Device.

#### 3. Scan the code.

#### 4. Your session is saved to `session.db` for reuse.

## Chat History & Receiving

Messages are saved locally in `history.db`, so conversations survive restarts. Open a contact with `Enter` to see its full history and reply in the same view. Incoming messages arrive live; press `Tab` for a list of recent chats. Reactions are stamped in the message's state column and persist in `history.db`.

Connection diagnostics are appended to `whatsapp.log` so they do not interfere with the terminal UI.

Incoming images are downloaded automatically and shown inline. In terminals with Sixel graphics (foot, WezTerm, Konsole, xterm, iTerm2, Windows Terminal 1.22+, and tmux 3.4+ running in one of them) images are drawn at full resolution; elsewhere they fall back to truecolor half-blocks. Set `WHATSAPP_TUI_IMAGES=blocks` to always use half-blocks, or `WHATSAPP_TUI_IMAGES=sixel` to force Sixel when detection misses your terminal. Previews use the available chat width and height, and captions appear beneath the preview. Run `/save` to save the latest downloadable media in the open chat. While a picker is active, it saves the highlighted message instead. Files are written to `downloads/` (gitignored).

Other incoming media types, such as videos, audio, stickers and documents, appear as bracketed entries in the transcript and can be saved on demand. Document labels are underlined: left-click one (the app enables terminal mouse reporting) to open a small chooser with **Download to downloads/** and **Open with system app**. The keyboard fallback is `/doc`, which opens the newest document in the chat; use `↑/↓` or `d`/`o` in the chooser, `Enter` to confirm and `Esc` to cancel. Open always saves the file first, then hands it to `xdg-open`, `open` or the Windows shell. Their original media metadata is stored in `history.db` so they can be re-downloaded later if needed. Images and files you send are cached in the local `media/` folder (gitignored). Images are limited to 16 MB for inline sending; larger images and all other file types are sent as documents.

### Voice messages and videos

Run `/voice` in a chat to start recording from your default microphone, then `Enter` to send it as a WhatsApp voice note (with duration and waveform) or `Esc` to discard it. Run `/play` to play a voice message: the newest one is selected, `↑/↓` picks another and `Enter` plays it. Run `/play` again to stop playback. Voice messages you receive are downloaded when you first play them, and quiet ones are played at normal loudness.

Videos are in the same `/play` list. A terminal can't play video, so they open in their own window and are downloaded the first time you play them.

This uses [ffmpeg](https://ffmpeg.org), which isn't bundled. Install it once and the app finds it automatically:

```bash
sudo pacman -S ffmpeg      # Arch
sudo apt install ffmpeg    # Debian/Ubuntu
brew install ffmpeg        # macOS
winget install ffmpeg      # Windows (restart the terminal afterwards)
```

Playback uses `ffplay`, which comes with ffmpeg, or `mpv` if that's what you have. On macOS, allow your terminal to use the microphone when asked.

Incoming WhatsApp calls appear as a banner. You can reject them with `Ctrl+D` or hide the alert with `Esc`. `whatsmeow` does not support starting or answering calls, so `/open` opens the contact's chat in WhatsApp Desktop/Web where you can use the call button.

### Slash commands

App actions are typed as commands in the chat composer or a list search box. `/help` prints the full list inside the app. To send a literal slash message, double it: `//help` sends `/help`.

| Command | Action |
| --- | --- |
| `/help` | Open the command list (also `F1`): what each command does, type to filter, `Enter` runs one |
| `/act` | Pick a message to reply to, forward, copy, star, see info for, edit or delete |
| `/file [path]` | Send a local file; with no path (or a folder), browse for one: type to filter, Enter opens a folder or sends, ← goes up |
| `/voice` | Record a voice message (`Enter` send, `Esc` discard) |
| `/later [message]` | Ask when to send a message, or open Scheduled with no message |
| `/play` | Pick a voice message or video; run again to stop playback |
| `/save` | Save the highlighted media |
| `/doc` | Open the newest document's action chooser (Download / Open) |
| `/emoji` | Open the emoji picker (same as `Ctrl+E`) |
| `/editor [text]` | Write the message in `$VISUAL` or `$EDITOR`; `Ctrl+X` does the same with the text already typed |
| `/react` | Pick a message and choose a reaction with `1`–`6`, or `+` for any emoji |
| `/name` | Add or rename the current contact |
| `/new [number]` | Add a contact |
| `/delete` | Delete the selected contact |
| `/open` | Open the direct chat in WhatsApp Desktop/Web |
| `/recents` | Open recent chats |
| `/find words` | Search the chat: `↑/↓` (or `n`/`N`) older/newer match, `Enter` stay, `Esc` back |
| `/starred` | Walk the chat's starred messages |
| `/paste` | Send the image or files on the clipboard |
| `/poll Q \| a \| b` | Send a poll; `/poll -m …` allows several answers |
| `/mute [8h\|1w\|always\|off]` | Mute the chat (8 hours by default; again to unmute); `/unmute` |
| `/pin` | Pin or unpin the chat |
| `/media` | Gallery of the chat's photos, videos, documents and audio: `←↑↓→` move, `Tab` switch tab, `Enter` open, `d` download, `g` show in chat, `Esc` close |
| `/info` | Chat or group info: members, admins, created, starred count |
| `/export [txt]` | Write the whole chat to `downloads/` as Markdown (or plain text) |

### Keyboard shortcuts

Typing `/` in a chat lists matching commands above the composer (`↑↓` choose, `Enter` run, `Tab` complete, `Esc` hide), so you rarely need `/help`.

Navigation and editing keys stay as keys; app actions use slash commands above. `Ctrl+C` quits, `Ctrl+U` clears an input, `Ctrl+N` adds a composer line, `Ctrl+E` opens the emoji picker and `Ctrl+X` opens the message in your editor.

| Screen | Keys |
| --- | --- |
| Contacts | `↑/↓` navigate, `Enter` open chat, `/new`, `/name`, `/delete`, `Tab` recent chats, `/open`, `Esc` clear search, `q` quit |
| Chat | type to compose or a `/command`, `Enter` send or run, `^N` new line, `/later` schedule (with no message: open Scheduled), `^E` emoji picker (arrows move, `Tab` category, type to search, `Enter` insert, `Backspace` removes the last emoji, `Esc` close), `/file` browse for a file (type to filter, `Tab` mark several, `Enter` open folder or choose, `←` up, or paste a path), then type an optional caption and `Enter` send (`Esc` cancel), `@` in groups suggests members (`Tab`/`Enter` insert), `/voice` record (`Enter` send, `Esc` discard), `/play` play (`↑/↓` pick, `Enter` play, `/play` again stops), `/save` save media, mouse click a document to choose Download/Open (or `/doc` for the keyboard fallback: `↑/↓` or `d`/`o`, `Enter`, `Esc`), `↑/↓` scroll, `/react` (`↑/↓` pick, `1`–`6` choose, `+` any emoji, same emoji again removes, `Esc` cancel), `/act` (`↑/↓` pick, `r` reply, `f` forward (`Space` marks up to 5 chats, `Enter` sends), `c` copy, `s` star, `i` info, `e` edit, `d` delete then `y`, `Esc` cancel; `Esc` also cancels a pending reply or edit), `/name` rename contact, `/open` WhatsApp, `Esc` back, `Ctrl+C` quit |
| Recent chats | `/` search or command, `↑/↓` navigate, `Enter` open, `s` save contact, `a` archive/unarchive, `p` pin/unpin, `m` mute 8 h/unmute, `v` show archived chats, `Tab` back, `/open` WhatsApp, `q` quit |
| Call alert | `Ctrl+D` reject, `Esc` hide |

## Send from the command line

Send messages and files without opening the app, from scripts, cron jobs or CI:

```bash
whatsapp-tui send me "Build finished"                # message yourself, e.g. as a phone notification
whatsapp-tui send Rahul "Running 10 minutes late"    # a contact, group or channel by name
whatsapp-tui send "+91 98765 43210" "Hi"             # a phone number with country code
whatsapp-tui send Family --file photo.jpg "From the trip"   # a file, with an optional caption
make test 2>&1 | tail -20 | whatsapp-tui send me     # the message from standard input
```

- **Who to send to:** `me`, a name from `contacts.json` or your phone's address book, a group or channel title, a phone number, or a WhatsApp ID. Part of a name works when it matches only one chat. Otherwise the command lists the matches so you can be more specific.
- **Files:** photos are sent as images, and anything else as a document.
- **If the app is open,** the command sends through it and the message appears in the chat straight away. WhatsApp allows one connection per linked device, so this is how both can be used together.
- **Otherwise** it connects with your saved session, sends, saves any messages that arrived meanwhile to your history, and disconnects. This takes a few seconds. Log in with the app once first.
- **Folder:** it uses the `session.db` in the current folder, or the one next to the program. To use another folder, add `--dir`, e.g. `whatsapp-tui --dir ~/whatsapp send me "hi"`.
- **Exit codes:** `0` sent, `1` failed (the reason is printed), `2` wrong usage. Run `whatsapp-tui send --help` for the full help.

### Tab completion for contacts

Type `whatsapp-tui send As` and press `Tab` to pick from your contacts and groups. Capitals don't matter, and a word in the middle of a name works too (`gupta` finds "Ashank Gupta").

**Turning it on:**
- **Linux packages** (`.deb`, `.rpm`, Arch): it works out of the box for bash, zsh and fish.
- **Everyone else:** run this once, then open a new terminal:

  ```bash
  whatsapp-tui completion install
  ```

  It finds your shell (zsh, bash, fish or PowerShell) and adds a short, clearly marked block to its settings file. Run it again any time; it won't add a second copy. `whatsapp-tui completion uninstall` removes it again.

On Windows, PowerShell blocks profile scripts by default. If it does, `completion install` tells you the one command that allows them for your account.

**Where suggestions come from:** your saved contacts, your phone's address book and your groups. They show up instantly, without going online. Group names are remembered each time the app runs, so open the app once after updating. When several people share a name, each is offered with their number, e.g. `Rahul (+91 98765 43210)`.

`whatsapp-tui send` finds your data in the folder you run it from, or next to the program itself, so it works from anywhere. To use another folder, add `--dir`.

## Scheduled messages

Write a message now and have it sent later. WhatsApp itself can't do this.

**In the app:** type `/later your message`, then say when: `9:00`, `6pm`, `tomorrow 8am`, `in 2h`, `fri 18:30`, `25 dec 00:00` or `2026-12-31 23:59`. The time is shown as you type, so you can check it before pressing `Enter`. The chat then shows a line like *🕒 2 scheduled · next tomorrow 09:00*.

Run `/later` with no message to see everything scheduled: `Enter` sends it now, `e` changes the time, `d` cancels it, and `o` opens the chat.

**From the command line:**

```bash
whatsapp-tui send Mom --at "tomorrow 9:00" "Happy birthday! 🎂"
whatsapp-tui send me --at "in 30m" "Take the laptop charger"
whatsapp-tui send Team --at "fri 17:00" --file report.pdf "Weekly report"
whatsapp-tui schedule                 # list them
whatsapp-tui schedule cancel 3        # cancel by ID
```

**When they're sent:**
- **While the app is open:** on time.
- **While the app is closed:** turn on background sending once with `whatsapp-tui schedule install`. It adds a small timer that checks every minute: a systemd timer (or cron) on Linux, launchd on macOS, Task Scheduler on Windows. `whatsapp-tui schedule uninstall` turns it off. The computer has to be on; on Linux you also have to be logged in.
- **If the computer was off** and a message is more than 6 hours late, it isn't sent on its own. A birthday wish shouldn't arrive the next evening. It shows as *missed* in the list, where you can send it, give it a new time, or cancel it.

Each message is sent only once, even with the app and the timer both running. If something goes wrong, it's retried with the same message ID, so it can't arrive twice.

## Disclaimer

#### This project uses an unofficial WhatsApp Web API, which may stop working if WhatsApp changes its internal protocol. Use responsibly. This is meant for educational or personal use only.

## Contributing

Pull requests are welcome! If you have ideas for improvement, feel free to open an issue or PR.


## License

MIT License
© 2026 Ashank Gupta

