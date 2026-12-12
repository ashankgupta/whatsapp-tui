---
version: 1
slug: "tui"
primary_target: "tui"
related_targets: []
---

Scope: terminal TUI screens for `whatsapp-tui`; visitor mode Operate.

## Direction contract

THESIS: The chat screen is a familiar WhatsApp-like transcript: incoming bubbles on the left, outgoing bubbles on the right, and the newest messages just above a rounded composer. Every conversation stays readable without learning a new metaphor.

OWN-WORLD: Deep slate bars and surfaces, teal accents, bright-green unread badges and outgoing bubbles, and soft off-white reading text. The terminal translation uses exact-width monospace, rounded bubble borders, two-line list rows with coloured initial avatars and single-column glyphs. Type differs by weight and colour, never by size; direction is carried by fill and alignment.

STORY: The user sees the active conversation fill the pane, reads names and previews in two-line rows, follows a bottom-aligned bubble transcript, and trusts bright-green badges for unread state. Navigation and editing keys stay keys; app actions stay typed `/commands`.

FIRST VIEWPORT: A two-line chat header carries the avatar, name, subtitle and back hint. The body holds date chips and bubbles; a rounded composer with its optional banner sits above the keyboard hints. Recent chats stay one `Tab` away; no side rail and no conversation rack.

FORM: user-pinned restoration of the familiar WhatsApp-like desk; seed: 46d2f258b023d862

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
