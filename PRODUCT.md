# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

> The impeccable schema has no `terminal` value. This product is a terminal TUI on Linux, macOS, Windows and FreeBSD; web tooling and browser captures do not apply to its screens.

## Users

The primary user is the owner: a keyboard-first power user who keeps WhatsApp open as a linked device while working in a terminal. The job is to read, reply, search, save media, manage contacts and schedule messages without leaving the terminal or reaching for a phone.

## Product Purpose

A terminal client that keeps WhatsApp reachable inside a terminal workflow. Success means messages are handled quickly and calmly: the right conversation is visible, unread state is trustworthy, composing never blocks, and background delivery works without the user babysitting it.

## Positioning

A terminal messenger that keeps the familiar WhatsApp desktop feel: slate bars, teal accents, green outgoing bubbles and calm off-white text. Contacts and recent chats are two-line rows with coloured initial avatars; the open chat is a transcript of left-aligned incoming and right-aligned outgoing bubbles, with the newest messages just above a rounded composer. Recent conversations stay one `Tab` away; there is no side rail. Unread counts are bright-green badges and stay until WhatsApp accepts the receipt.

## Operating Context

Runs as a linked device, logging in by QR like WhatsApp Web. The app keeps `session.db`, `history.db`, `contacts.json`, `unread.json`, `media/`, `downloads/` and `whatsapp.log` in its current directory. A control socket lets `whatsapp-tui send` and `schedule run` talk to the open app; a daemon can listen when the TUI is closed. Images use Sixel or truecolor half-blocks, with ffmpeg used for voice and video. Terminal size changes and line budgets are part of the interface contract.

## Capabilities and Constraints

Confirmed capabilities: contacts and address-book names, chat and recent-chat lists with search, archived chats, read receipts and unread mirroring, message history, replies, edits, deletes, reactions, media send/save, voice recording and playback, image previews, scheduled messages with background sending, shell completion, daemon notifications and command-line sending.

Confirmed constraints: all features, keybindings, commands, data files and protocol flows remain unchanged — only screens may change. Builds stay `CGO_ENABLED=0` with pure-Go SQLite; no C dependencies. Only one linked-device connection may exist at a time. ffmpeg is optional at install time but required for audio/video features. Real messages must never be sent during UI testing, and test copies consume messages from the same linked device. Layout is computed, not measured; exact line budgets must be preserved.

The UI is a Bubble Tea v1 terminal application using lipgloss and `x/ansi`, backed by whatsmeow.

## Brand Commitments

Name: `whatsapp-tui`. The shipped surface keeps the familiar dark WhatsApp-like desk: slate bars, teal accents, green outgoing bubbles and two-line list rows. Colored initial avatars, accented search hits, grouped bubbles, compact state chips and centered empty states make the same desk calmer to scan. Keyboard operation, slash commands, data files and every WhatsApp behaviour are unchanged.

## Evidence on Hand

`README.md` and `CLAUDE.md` document behavior, keybindings, data files and visual system. Representative code lives in `tui/`, `whatsapp/`, `history/`, `schedule/`, `cli.go` and `daemon.go`. The current UI is verified with synthetic ANSI fixtures and their headless PNG renderings under `tui/testdata/captures/`; no account, session database, contact list or real chat is represented there.

## Product Principles

- Preserve the product truth: every behavior, shortcut, command and stored file stays intact.
- Read the conversation as a chat transcript: direction, alignment and bubble fill explain who said what.
- Give the active conversation the whole terminal; wayfinding belongs in the header and footer, not side panels.
- Keep messages as rounded bubbles with their own timestamps, so long and short lines stay readable.
- Keep the keyboard the primary interface; never block typing, scrolling or message handling with decorative work.
- Treat unread state, history and delivery as trust surfaces — the badge and bubble must be unambiguous.
- Keep the WhatsApp-like vocabulary consistent across chat, contacts, scheduled messages, pickers and forms.

## Accessibility & Inclusion

Keyboard-only operation is mandatory. UI glyphs stay single-column where layout math depends on them. Terminal width and height changes must not clip input or records.
