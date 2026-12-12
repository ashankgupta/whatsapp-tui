# Features: v1.6.0 batch (done)

All features in this batch are implemented, tested and released in
**v1.6.0**. Each section says how the feature is used and how it is built.
Everything follows the rules in `CLAUDE.md`: no CGO, nothing blocks
`Update`, new panels draw in place of the chat body or over the finished
frame (so `chatLineBudget()` and friends stay exact), and every new key or
command shows in the footer and in `/help`.

| # | Feature | Status |
| --- | --- | --- |
| 4 | Search inside a chat | ☑ Done |
| 5 | Captions on files | ☑ Done |
| 6 | Paste an image or file from the clipboard | ☑ Done |
| 7 | Forward a message | ☑ Done |
| 8 | Send several files at once | ☑ Done |
| 9 | @mentions in groups | ☑ Done |
| 10 | Group info and message info | ☑ Done |
| 11 | Mute, pin and star | ☑ Done |
| 12 | Create polls | ☑ Done |
| 13 | Link previews | ☑ Done |
| 14 | Export a chat | ☑ Done |
| 15 | Media gallery | ☑ Done |
| 16 | Command help card and suggestions | ☑ Done |

Fixes shipped with the batch:
- Messages sent from the phone while the app was closed were dropped by the daemon.
- Replies to your own messages showed another person's name (own LID).
- Copy on Windows uses the clipboard API, so Unicode survives.
- Images saved while the app was closed download when their chat opens.
- Images at the top of the view were hidden by the chat wallpaper; images
  now take at most half the chat height.

---

## 4. Search inside a chat

**Use:** `/find <words>` (alias `/search`) in a chat. The chat jumps to the
newest match and outlines it; matching words are highlighted in every
bubble. `↑`/`k`/`n` older match, `↓`/`j`/`N` newer, `Enter` stays on the
match, `Esc` goes back. The status line says `Match 3 of 12`. `/starred`
walks the chat's starred messages the same way.

**Build:** `tui/find.go`. Every word must appear (case-insensitive) in the
text, file name or link title. When the oldest match is older than the
loaded page, older history is loaded (up to 5000 messages) with
`loadHistoryFor`. Find mode reuses the selection view and counts as
`selecting()`, so new messages don't pull the view away.

## 5. Captions on files

**Use:** choosing files (browser, `/file <path>` or `/paste`) no longer sends
at once. A banner says `📎 Sending report.pdf · type a caption · Enter send ·
Esc cancel`; `Enter` sends with what was typed (empty = no caption). A slash
command typed there still runs; `//text` sends a caption starting with `/`.

**Build:** `tui/attach.go`. `m.pendingFiles` holds the paths; the banner is
the composer banner line counted by `composerLines()`. With several files
the caption goes on the first, as WhatsApp does.

## 6. Paste an image or file from the clipboard

**Use:** `/paste` sends a screenshot or copied image (as a photo), or files
copied in the file manager, through the caption step.

**Build:** `tui/paste*.go`, without CGO:
- **Linux/BSD:** `wl-paste` on Wayland, `xclip` on X11. Copied files come as
  `text/uri-list` or GNOME's `x-special/gnome-copied-files`; a copied
  absolute path counts too. Images as `image/png` (or jpeg/webp/gif).
- **macOS:** `osascript` reads `«class furl»` for files and `«class PNGf»`
  for images.
- **Windows:** user32 directly: `CF_HDROP` via `DragQueryFileW`, else
  `CF_DIB` decoded by `decodeDIB` (pure Go, because `x/image/bmp` rejects the
  32-bit `BI_BITFIELDS` bitmaps screenshots use) and saved as PNG. Tested
  against a real clipboard under Wine.

Images are written to `media/pasted-<time>.png`.

## 7. Forward a message

**Use:** `/act`, pick a message, `f`. A chat chooser opens (recent chats and
contacts, type to filter); `Space` marks up to 5 chats, `Enter` forwards.
Forwarded bubbles show `↪ Forwarded`.

**Build:** `tui/forward.go`. Text goes out as an `ExtendedTextMessage`;
received media is re-sent from its stored `MediaRaw` with the same media
keys (no download or upload); our own media is uploaded again from the
cached file. All carry `ContextInfo{IsForwarded, ForwardingScore}` and drop
reply quotes. Copies are saved with the new `forwarded` column, and incoming
forwarded messages are marked too.

## 8. Send several files at once

**Use:** in the file browser, `Tab` marks or unmarks a file; the header
counts the marks and `Enter` sends every marked file (after the caption
step). With nothing marked, `Enter` sends the highlighted file.

**Build:** `filePicker.marked` keeps absolute paths, so marks survive moving
between folders. Files upload one after another, labelled
`report.pdf (2 of 3)`; a failed file doesn't stop the batch and the final
status lists what failed.

## 9. @mentions in groups

**Use:** in a group, typing `@` shows matching members above the composer;
`↑`/`↓` choose, `Tab` or `Enter` inserts `@Name`, `Esc` hides the list.
Mentioned people are notified like on the phone, and received mentions show
`@Name` instead of numbers.

**Build:** `tui/mentions.go`. Members come from `whatsapp.GroupInfo` when a
group opens, cached in `m.groups` (shared with `/info`); named members are
listed before bare numbers. The draft maps each `@Name` to a JID; on send it
becomes `@<user>` and the JID goes into `ContextInfo.MentionedJID` (merged
with a reply's context). The list draws over the bottom body rows.

## 10. Group info and message info

**Use:**
- `/info` opens a card: for groups the description, creator, creation date
  and members (admins first); for direct chats the number and contact; plus
  archived/pinned/muted state, message, media and starred counts.
- `/act`, pick one of your messages, `i`: who it was delivered to, read by
  and played by, with times.

**Build:** `tui/info.go`, `whatsapp/receipts.go`, `whatsapp/groups.go`. A
`receipts` table keeps the highest status per message and person
(delivered < read < played). `ListenReceipts` feeds it, from the app and from
the daemon, so receipts are recorded while the app is closed too.

## 11. Mute, pin and star

**Use:**
- `/mute` (8 hours), `/mute 1w`, `/mute 30m`, `/mute always`, `/mute off`,
  `/unmute`; `m` toggles in Recent chats.
- `/pin`; `p` toggles in Recent chats. Pinned chats stay at the top.
- `/act`, pick a message, `s` stars or unstars it; starred bubbles show `★`.
- Rows show `Pinned` and `Muted`. Changes sync both ways with the phone.

**Build:** `whatsapp/settings.go`, `tui/settings.go`. Patches go through
`sendPatch`, the send → repair → retry path shared with archive; mute and pin
fall back to this device only. Stars live in a new `starred` column, so a
failed sync keeps the star and only warns. `ListenSettings` streams
`events.Mute`, `events.Pin` and `events.Star`. The daemon keeps muted chats
quiet (they still count as unread) and saves stars made on the phone.

## 12. Create polls

**Use:** `/poll Lunch? | Pizza | Sushi | Thai` sends a single-choice poll;
`/poll -m Question | a | b` allows several answers. 2–12 distinct options.

**Build:** `tui/poll.go` with `client.BuildPollCreation`; history stores the
same text `describe()` gives received polls.

## 13. Link previews

**Use:** a message with a link shows the page title and site under the text.
Sending a link attaches a preview that the recipient's phone shows.

**Build:** `tui/linkpreview.go`. Incoming previews are saved in new
`preview_title` and `preview_url` columns. Outgoing: the first `http(s)` link
is fetched inside the send `Cmd` (4 s, HTML only, first 512 KB) for
`og:title`/`og:description`, else `<title>`; failure sends without a preview.
`WHATSAPP_TUI_LINK_PREVIEWS=off` turns fetching off.

## 14. Export a chat

**Use:** `/export` writes the open chat to
`downloads/<chat name> - <date>.md`; `/export txt` writes WhatsApp-style
plain text.

**Build:** `tui/export.go` reads the whole chat from `history.db`: a title,
a heading per day, then each message with media labels, quotes and
`edited`/`forwarded`/`starred` marks. The file is written in a `Cmd`.

## 15. Media gallery

**Use:** `/media` (alias `/gallery`) opens everything shared in the chat,
newest first: **Media** (photos, videos `▶`, stickers) as a thumbnail grid,
**Docs** and **Audio** as lists. `←↑↓→` move, `Tab` switches tabs, `Enter`
opens with the system app, `d` downloads to `downloads/`, `g` shows the
message in the chat, `Esc` closes. Click selects, a second click opens.

**Build:** `tui/gallery.go`. Items come from the whole history. Thumbnails
use the downloaded file, else the JPEG thumbnail inside the message (cached
as `media/<id>-thumb.jpg`), else a placeholder; they go through
`imagePreview`, so Sixel and half-blocks both work. Stickers get thumbnails
because the WebP decoder is registered. Open and download reuse
`saveMediaCmd`.

## 16. Command help card and suggestions

**Use:** `/help` (or `F1` on any screen) opens a card listing every command,
grouped, with what it does; commands that only work elsewhere say where.
Typing filters by name or description, `Enter` runs the command (or puts
`/name ` in the input when it needs words after it), `Esc` clears the
search, then closes. In a chat, typing `/` shows matching commands above the
composer: `↑↓` choose, `Enter` runs, `Tab` completes, `Esc` hides.

**Build:** `commandDocs` in `tui/help.go` is the single source for both;
`TestEveryCommandHasHelp` fails when a command has no entry. The card is
composited onto the finished frame (`compositeCenter`); Sixel images are not
placed while it is open.

---

## Next ideas (not started)

- Delivery/read ticks on our own bubbles (the receipts table makes this small)
- Typing indicator and online/last seen in the header
- Poll vote counts and voting
- History recovery from the phone for messages missed before the daemon fix
- Drafts kept per chat, and a key to jump to the next unread chat
