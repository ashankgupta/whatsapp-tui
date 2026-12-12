---
name: WhatsApp TUI
description: A dark WhatsApp-like terminal messenger with teal accents, message bubbles and two-line chat rows
colors:
  body: "#0b141a"
  wallpaper: "#16242c"
  bar: "#202c33"
  surface: "#202c33"
  selected: "#2a3942"
  selection-bar: "#2fc5a5"
  border: "#3b4a54"
  text: "#e9edef"
  text-secondary: "#aebac1"
  text-tertiary: "#8696a0"
  accent: "#00a884"
  accent-bright: "#25d366"
  on-accent: "#0b141a"
  sent: "#005c4b"
  sent-muted: "#95d0c1"
  error: "#f15c6d"
  warning: "#ffbc38"
  info: "#53bdeb"
typography:
  body:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontSize: "1 cell"
    fontWeight: 400
    lineHeight: 1
  label:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontSize: "1 cell"
    fontWeight: 600
    lineHeight: 1
spacing:
  cell: "1ch"
  row: "1 line"
  gutter: "1ch"
components:
  bar:
    backgroundColor: "{colors.bar}"
    textColor: "{colors.text}"
    padding: "0 1ch"
  search-box:
    backgroundColor: "{colors.body}"
    textColor: "{colors.text}"
    borderColor: "{colors.border}"
    padding: "0 1ch"
  input:
    backgroundColor: "{colors.body}"
    textColor: "{colors.text}"
    borderColor: "{colors.accent}"
    padding: "0 1ch"
  bubble-in:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    padding: "0 1ch"
  bubble-out:
    backgroundColor: "{colors.sent}"
    textColor: "{colors.text}"
    padding: "0 1ch"
  selected-row:
    backgroundColor: "{colors.selected}"
    textColor: "{colors.text}"
    padding: "0 1ch"
  date-chip:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text-tertiary}"
    padding: "0 1ch"
  reaction-chip:
    backgroundColor: "{colors.selected}"
    textColor: "{colors.text}"
    padding: "0 1ch"
  unread-divider:
    textColor: "{colors.accent}"
  connection-pill:
    onlineColor: "{colors.accent-bright}"
    pendingColor: "{colors.warning}"
  wallpaper:
    backgroundColor: "{colors.body}"
    dotColor: "{colors.wallpaper}"
  document-link:
    textColor: "{colors.selection-bar}"
    underline: true
  document-chooser:
    backgroundColor: "{colors.bar}"
    borderColor: "{colors.accent}"
    optionColor: "{colors.surface}"
    selectedColor: "{colors.accent}"
    selectedTextColor: "{colors.on-accent}"
---

# Design System: WhatsApp TUI

## Overview

**Creative North Star: "The Familiar WhatsApp Desk".**

The terminal should feel like the WhatsApp desktop app the user already knows: deep slate chrome, teal actions, green outgoing bubbles and calm off-white text. The screen is a chat transcript, not a new metaphor. Contacts and recent chats use two-line rows with coloured initial avatars; the open chat has left-aligned incoming bubbles and right-aligned sent bubbles; the composer is a rounded, teal-outlined box above the keyboard hints.

This system restores the familiar WhatsApp-like visual language while keeping every feature, keybinding, slash command, data file and WhatsApp protocol flow exactly as built.

**Key Characteristics:**

- A familiar dark WhatsApp palette: slate bars, darker chat surface, teal accents, green sent bubbles
- Rounded message bubbles aligned by direction, with timestamps inside the bubble
- Two-line contact and chat rows with colored initial avatars, green unread badges and accented search hits
- A two-line chat header with the conversation name and subtitle
- Consecutive bubbles from one sender grouped with the timestamp on the last one; the last bubble carries a small tail
- Reaction chips inside the bubble, an unread divider above the first unread message and a faint dot wallpaper in spare chat space
- A live connection pill in the header, using green for online and amber while linking or reconnecting
- A rounded, teal-outlined composer with a quiet `/help` hint, pinned above the footer
- Compact state chips, centered empty states and shortened footer hints on narrow terminals
- Exact line and column budgets; every glyph stays one terminal cell

## Colors

The palette is the WhatsApp desktop palette. Teal marks focus and active controls; bright green marks unread state and success; a darker green carries sent bubbles. Red is an error, warning amber holds call banners, and blue is informational.

### Primary

- **Bar Slate**: Header and footer chrome, and the selected list-row surface.
- **Chat Surface**: Received bubbles and the dark body ground.
- **Teal Accent**: Composer outline, active search, selection bars and cursor.
- **Sent Green**: Outgoing message bubbles; timestamps on them use a muted mint.

### Secondary

- **Call Amber**: Incoming call banners and warnings.
- **Info Blue**: Informational hints.
- **Error Red**: Errors and failed states.

### Neutral

- **Primary Text**: Soft off-white for message bodies and names.
- **Secondary Text**: Previews and active metadata.
- **Tertiary Text**: Timestamps, subtitles, date chips and quiet hints.
- **Border Slate**: Search and input borders when they are not active.

### Named Rules

**The Bubble Rule.** Incoming messages are slate bubbles on the left; sent messages are green bubbles on the right. The last bubble in a run swaps one rounded corner for a one-column tail. Selection changes the bubble border to bright teal; it never replaces the bubble with a table row.

**The Unread Rule.** Unread counts use the bright-green badge with dark side rules, and the active chat gets a thin teal “new messages” rule above the first unread. A selected row deepens the slate selection surface, adds a brighter teal `▌`, and keeps the badge readable.

**The State Rule.** Scheduled `pending`, `missed`, `failed` and `sending` states use compact teal, red and blue chips in the time column. Reactions use lifted chips inside the bubble, not plain metadata. Search hits use the brighter teal, not the unread green. Consecutive messages from one sender share a label and show one timestamp at the end of the run.

**The Document Rule.** Document labels are underlined bright teal and clickable. Clicking (or `/doc`) opens a centered slate card in the chat body with two teal options: Download and Open. The selected option uses an accent fill with dark text; the card replaces body content for its lifetime and never adds chrome rows.

**The Ground Rule.** The chat body is quiet: a faint dot grid fills only spare rows above a short conversation. It is texture, not content, and never changes a line or column budget.

## Typography

There is one family: the terminal's monospace face. Body copy is regular weight; names, keys and labels are bold. No type grows beyond one cell wide or one line high. Message text is shown as typed; WhatsApp formatting, Markdown and HTML are not rendered.

## Layout

- **Header:** a two-line bar with avatar, conversation name, subtitle and back hint.
- **List screens:** one bar line, spacer, rounded search box, spacer, section label, two-line rows and the footer.
- **Chat body:** date chips between days; an optional unread divider and reaction chips inside bubbles; underlined document labels open a centered action card. Bubbles sit just above the composer, with the newest messages in view. Spare rows carry the faint dot wallpaper.
- **Composer:** optional banner line, rounded input, status line when present, and the keyboard-hint footer.
- **Narrow terminals:** the same structure survives 80×24 by narrowing bubbles and truncating previews, not by hiding the composer or footer.
- **Budgets:** `listRows()`, `chatLineBudget()` and `schedRows()` subtract the exact fixed chrome. Adding a line requires updating every affected budget.

## Elevation & Depth

There are no shadows or gradients. Depth comes from the darker body ground under slate bubbles, the green fill of sent bubbles, and rounded borders that read as solid cards. Selected rows and bubbles gain a teal edge, not a new panel.

## Shapes

Rounded corners are the one shape concession: search boxes, the composer, date chips and message bubbles use terminal rounded borders. Everything else is aligned text and single-cell glyphs.

## Components

- **Bar:** full-width slate line carrying `◆ WhatsApp`, the current section, online state or the back hint.
- **List row:** four-column colored initial avatar, bold name, preview, time and optional unread badge; the active row uses the WhatsApp selection surface and bright teal marker. Search hits accent the matching name or number.
- **Bubble:** one or more lines of message text, reactions, then a right-aligned timestamp on the last bubble of a sender run. Incoming and sent bubbles differ by fill and alignment; replies use a one-line muted quote divider.
- **Date chip:** centred surface-coloured chip between message days.
- **State chip:** compact teal, red or blue label in the scheduled row's time column.
- **Empty state:** centred title and next-action hint, never a blank pane.
- **Composer:** rounded teal-outlined box with a block cursor and a quiet `/help` or `/later` hint on the right; reply/edit and scheduled banners sit above it.
- **Status band:** one blank body line plus a full-width dot-prefixed message above the footer.
- **Keycap:** bold key names in the footer, separated by quiet dots; narrow terminals shorten labels instead of cutting them.

## Do's and Don'ts

**Do:**

- Keep every line exactly the pane width and every glyph single-column.
- Keep timestamps inside bubbles and unread badges on list rows.
- Use teal for active controls and selection, green for unread and success.
- Preserve the two-line row and bottom-aligned bubble flow at every supported size.
- Use synthetic fixtures for captures; never publish account, session or chat data.

**Don't:**

- Don't introduce ticket, receipt or console motifs; this is a chat transcript.
- Don't flatten bubbles into tables or align sent messages to the left.
- Don't use red for unread state or amber for ordinary status.
- Don't let a banner, status line or contact form push the composer off-screen.
- Don't render message text with Markdown, HTML or WhatsApp formatting.
