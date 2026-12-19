---
name: CortexIQ
description: A metro screen for reading and correcting what an agent remembers, where type and flat colour are the interface.
colors:
  bg: "#000000"
  panel: "#141414"
  panel-2: "#1f1f1f"
  panel-3: "#2b2b2b"
  border: "#2b2b2b"
  border-2: "#454545"
  field: "#737373"
  fg: "#ffffff"
  fg-2: "#e0e0e0"
  muted: "#b0b0b0"
  dim: "#999999"
  accent: "#00c4ee"
  accent-ink: "#000000"
  accent-2: "#38d4f7"
  accent-soft: "rgba(0, 196, 238, 0.16)"
  accent-line: "rgba(0, 196, 238, 0.6)"
  green: "#a4e400"
  red: "#ff6b6b"
  yellow: "#ff9a1f"
  hover: "rgba(255, 255, 255, 0.07)"
  hover-2: "rgba(255, 255, 255, 0.12)"
  scrim: "rgba(0, 0, 0, 0.72)"
  tile-cyan: "#00c4ee"
  tile-magenta: "#ff4d9d"
  tile-lime: "#a4e400"
  tile-orange: "#ff9a1f"
  tile-plain: "#1f1f1f"
  tile-ink: "#000000"
  flood-muted: "#00303b"
  flood-red: "#6b0014"
  light-bg: "#ffffff"
  light-panel: "#f4f4f4"
  light-panel-2: "#ececec"
  light-panel-3: "#e0e0e0"
  light-border: "#e0e0e0"
  light-border-2: "#c4c4c4"
  light-field: "#808080"
  light-fg: "#000000"
  light-fg-2: "#222222"
  light-muted: "#4a4a4a"
  light-dim: "#5c5c5c"
  light-accent: "#00647d"
  light-accent-ink: "#ffffff"
  light-accent-2: "#005f78"
  light-green: "#456300"
  light-red: "#b3001f"
  light-yellow: "#8a4a00"
  light-tile-plain: "#ececec"
  brand-plate: "#eef1fa"
typography:
  display:
    fontFamily: "Segoe UI Variable Display, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "clamp(44px, 5.4vw, 84px)"
    fontWeight: 200
    lineHeight: 1.04
    letterSpacing: "-0.03em"
  figure:
    fontFamily: "Segoe UI Variable Display, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "44px"
    fontWeight: 200
    lineHeight: 1
    letterSpacing: "-0.02em"
    fontFeature: "\"tnum\""
  figure-wide:
    fontFamily: "Segoe UI Variable Display, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "60px"
    fontWeight: 200
    lineHeight: 1
    letterSpacing: "-0.02em"
    fontFeature: "\"tnum\""
  lead:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "27px"
    fontWeight: 300
    lineHeight: 1.3
  headline:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "26px"
    fontWeight: 300
    lineHeight: 1.2
  nav:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "23px"
    fontWeight: 300
    lineHeight: 1.4
  title:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "19px"
    fontWeight: 300
  read:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.55
  body:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.55
  control:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "13.5px"
    fontWeight: 400
  meta:
    fontFamily: "Segoe UI, Segoe UI Variable Text, ui-sans-serif, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "12.5px"
    fontWeight: 400
  mono:
    fontFamily: "ui-monospace, Cascadia Code, JetBrains Mono, Consolas, monospace"
    fontSize: "12px"
rounded:
  none: "0px"
spacing:
  xs: "6px"
  tile-gap: "8px"
  sm: "10px"
  md: "18px"
  lg: "28px"
  xl: "32px"
components:
  button:
    backgroundColor: "{colors.panel-3}"
    textColor: "{colors.fg}"
    typography: "{typography.control}"
    rounded: "{rounded.none}"
    padding: "7px 15px"
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.none}"
    padding: "7px 15px"
  button-danger:
    textColor: "{colors.red}"
    rounded: "{rounded.none}"
    padding: "7px 15px"
  row-action:
    textColor: "{colors.muted}"
    typography: "{typography.meta}"
    rounded: "{rounded.none}"
    padding: "3px 10px"
  input:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.none}"
    padding: "8px 12px"
  nav-item:
    textColor: "{colors.dim}"
    typography: "{typography.nav}"
    padding: "2px 8px"
  nav-item-active:
    textColor: "{colors.accent}"
  nav-count:
    backgroundColor: "{colors.tile-magenta}"
    textColor: "{colors.tile-ink}"
    padding: "0 6px"
    height: "20px"
  stat-tile:
    backgroundColor: "{colors.tile-plain}"
    textColor: "{colors.fg}"
    rounded: "{rounded.none}"
    padding: "12px 14px"
    height: "116px"
  stat-tile-total:
    backgroundColor: "{colors.tile-cyan}"
    textColor: "{colors.tile-ink}"
    padding: "10px 14px"
    height: "104px"
  stat-tile-magenta:
    backgroundColor: "{colors.tile-magenta}"
    textColor: "{colors.tile-ink}"
    padding: "12px 14px"
    height: "96px"
  stat-tile-lime:
    backgroundColor: "{colors.tile-lime}"
    textColor: "{colors.tile-ink}"
    padding: "12px 14px"
    height: "96px"
  stat-tile-orange:
    backgroundColor: "{colors.tile-orange}"
    textColor: "{colors.tile-ink}"
    padding: "12px 14px"
    height: "96px"
  context-flood:
    backgroundColor: "{colors.tile-cyan}"
    textColor: "{colors.tile-ink}"
    padding: "10px 22px 32px"
  source-tile:
    backgroundColor: "{colors.bg}"
    textColor: "{colors.fg}"
    rounded: "{rounded.none}"
    padding: "11px 13px"
  tag-chip:
    textColor: "{colors.muted}"
    typography: "{typography.meta}"
    rounded: "{rounded.none}"
    padding: "2px 9px"
---

# Design System: CortexIQ

## Overview

**Creative North Star: "The Metro Screen"**

Type and flat colour are the interface. The ground is pure black, figures and states sit in square flat tiles of cyan, magenta, lime and orange, and page titles and navigation are large, light, lowercase Segoe. It replaces the category-standard dashboard, which read as too generic (chosen by the user, 19 December 2026).

Underneath is a familiar three-column working tool: text navigation, the list, and a context column that turns solid cyan while a memory is open. Remembered sentences stay plain and readable; the loudness belongs to titles, counts and the opened memory. Dark is the base; the light theme is the same system on white, with the same tiles.

**Key Characteristics:**
- Pure black ground, or pure white in the light theme.
- Flat square tiles in four colours, always with black ink.
- Giant light lowercase titles and a text-only navigation list.
- Zero corner radius and no blurred shadow.
- The opened memory floods the context column cyan, with its sources as black tiles.

Bordered stat cards, icon chrome in the navigation and one quiet accent on grey are rejected.

## Colors

Four saturated flat colours on an unhued black, each with a fixed job. Unprefixed tokens are the dark theme; `light-` tokens are the light theme (`html[data-theme="light"]`). The `tile-` colours are the same in both.

### Primary
- **Signal Cyan** (`accent`, `tile-cyan`): the current page, selection, focus, the primary button, the fact mark and confidence bar, the two big totals and the flooded context column. In the light theme, cyan used as ink or line becomes a deep teal (`light-accent`); the tiles stay bright.
- **Link Cyan** (`accent-2`, `light-accent-2`): text links, "View all", the selected tag filter and the testing or completed state.

### Secondary
- **Contradiction Magenta** (`tile-magenta`): the contradictions tile and the waiting count beside "review" in the navigation.
- **Hypothesis Lime** (`tile-lime`, `green`): hypotheses to confirm, and the active or confirmed state.
- **Goal Orange** (`tile-orange`, `yellow`): goals that look finished, and pending, low confidence or work in progress.

### Neutral
- **Ground** (`bg`): the page, both side columns and the sticky header.
- **Steps** (`panel`, `panel-2`, `panel-3`): inputs and dialogs; code and tooltips; the fill of a button. `tile-plain` is the uncoloured tile.
- **Lines** (`border`, `border-2`): row and column dividers; then control outlines and the ring around floating surfaces.
- **Field Edge** (`field`): the outline of inputs and selects, kept at 3:1 on the page and on a panel.
- **Ink** (`fg`, `fg-2`, `muted`, `dim`): all four carry text.
- **Tile Ink** (`tile-ink`, `flood-muted`, `flood-red`): black, a dark teal for secondary text and a dark red for destructive links on solid cyan.
- **Brand Plate** (`brand-plate`): the light square behind the brain mark, in both themes.

### State
- **Red** (`red`): destructive actions, withdrawn or rejected, errors.

The graph has its own categorical series for namespaces and relations (defined in `app.js`); those colours identify data series and are not interface colours.

### Named Rules
**The Colour Says What Rule.** Cyan is position and selection; magenta, lime and orange say what kind of thing waits. If a colour says neither, use the plain tile.

**The Zero Stays Plain Rule.** A tile takes its colour only when there is something to count. At zero it falls back to plain and muted.

**The Black On Colour Rule.** Text on a colour tile or on the flood is black or near-black, never white.

**The Mark And Word Rule.** State is a small coloured square followed by a word, never colour alone.

**The Contrast Rule.** Text holds 4.5:1 on every ground, tile and panel in both themes.

## Typography

**Display Font:** Segoe UI Variable Display (with Segoe UI, system-ui)
**Body Font:** Segoe UI (with Segoe UI Variable Text, system-ui)
**Mono Font:** ui-monospace (with Cascadia Code, JetBrains Mono, Consolas)

**Character:** White Segoe as ink. Hierarchy comes from a wide jump in size and a light weight, not from bold.

### Hierarchy
- **Display** (200, clamp 44px to 84px, 1.04, -0.03em, lowercase): the page title, on one line. 46px up to 860px.
- **Figure** (200, 44px, tabular): the number in a tile; 60px in the two wide totals, 30px in the small total columns, 34px on timeline and cleanup tiles.
- **Lead** (300, 27px, 1.3): the opened memory on the flood. Over 200 characters it becomes 400, 16px, 1.55.
- **Headline** (300, 26px, lowercase): section headings on the page.
- **Nav** (300, 23px, lowercase; active 400): the navigation list. Sub-page tabs and group headings use **Title** (300, 19px, lowercase).
- **Read** (400, 15px, 1.55, max 72ch): every remembered sentence in a list and every generated answer.
- **Body** (14px, 1.55): default text and table cells. **Control** (13.5px): buttons. **Meta** (12.5px): row metadata, table headers and field labels.
- **Mono** (12px, `dim`): ids, refs and clocks.

A word in place of a count (a date, "Healthy") drops to 24px at weight 300.

### Named Rules
**The Light Giant Rule.** Anything large is weight 200 or 300. Semibold is for small text: a primary button, a column section head.

**The Lowercase Frame Rule.** Page titles, navigation, tabs, section headings and tile labels are set lowercase by CSS; the source string stays sentence case. Remembered text, metadata, buttons and the context column's section heads keep their case.

**The One Size Rule.** A remembered sentence has the same size wherever it is listed.

**The Verbatim Rule.** A stored memory is plain pre-wrapped text. Markdown rendering is for generated text only.

## Layout

Three columns: navigation (224px), content (32px side padding) and context (420px, 520px from 1601px, resizable down to 320px). The content column has a sticky black header with the giant title, a one-line subtitle and, for areas with several pages, a row of lowercase text tabs. Navigation and context column scroll on their own and stay in view.

The overview reads top to bottom: a six-column totals grid (facts and episodes each take three; the rest are small columns under a 2px top rule), three waiting tiles across, the waiting rows, the consolidation line and recent facts. Tiles sit 8px apart; sections are 28 to 30px apart; rows have 10 to 11px above and below.

- From 1361px the context column can be collapsed to nothing; pages with no row detail drop it.
- Up to 1360px it is a slide-over with a scrim.
- 861px to 1000px: the navigation narrows to 168px with 19px entries.
- Up to 860px: one column; the navigation becomes a bar on top with a single horizontally scrolling row of page names, and the subtitle is hidden.
- Up to 600px the small totals go three to a row, a result's score moves under its text and narrow lists stack each row into a block.
- On coarse pointers and up to 860px, controls are at least 44px tall.

The server-rendered pages (sign-in, memoryspaces, account, administrator) share the palette, square corners and follow the operating system's theme. Their type and geometry are their own and are not part of this system.

## Elevation & Depth

Flat. Depth comes from black against tone, colour fields and 1px lines. Nothing casts a blurred shadow; a surface that floats over others (dialog, command palette, popover, graph panel and tooltip, toast, slide-over column) is marked by a hard 2px ring, and a scrim sits behind the dialog and slide-over.

### Shadow Vocabulary
- **Float Ring** (`box-shadow: 0 0 0 2px` in `border-2`): the only outer shadow.

### Named Rules
**The No Blur Rule.** Separation is a line, a tone or a field of colour, never a soft shadow.

## Shapes

Everything is square: tiles, buttons, inputs, dialogs, toasts, chips, count badges, state marks and confidence bars have a radius of 0. Lines are 1px; a 2px line marks the active tab, the head of a small total and a tile outline on hover.

## Components

Flat and direct: a fill or a colour field at rest, an outline on hover, a 2px cyan focus outline offset by 2px.

### Buttons
- **Shape:** square, 7px by 15px, solid `panel-3` fill, transparent border.
- **Hover:** a 1px `fg` outline.
- **Primary:** solid cyan with black ink, semibold; brightens slightly on hover.
- **Danger:** red text on a red-tinted outline; a faint red fill on hover.
- **Row action:** smaller (3px by 10px), outlined in `border-2`, muted. In the fact and episode lists they appear on hover, focus or selection, and are always visible without hover.
- **Press:** every button moves down 1px. Disabled drops to about half opacity.

### Inputs / Fields
Square, `panel` fill, `field` outline. Focus turns the outline cyan with a 3px soft cyan ring. The namespace select in the navigation has no fill.

### Navigation
- **List:** text only, large, light, lowercase, no icons and no group headings on screen; a gap separates the groups. Resting `dim`, hover `fg`, current page cyan. "review" carries a square magenta count.
- **Tabs:** lowercase text with a 2px cyan underline on the active page.
- **Quick jump:** `Ctrl K` / `Cmd K` opens a command palette with a cyan-tinted highlighted row.

### Stat tiles (signature)
A flat square: the figure at the top, a lowercase label at the bottom, no icon and no border. Clickable tiles gain a 2px `fg` inner outline on hover and tip back slightly when pressed (rotateX 6deg, scale 0.98). The minor totals drop the fill and hang from a 2px top rule.

### Context flood (signature)
Opening a memory turns the whole column solid cyan and rebinds its ink, lines and focus to black. The memory is set large and unboxed, sources are black tiles with white text, and metadata is a two-column grid with hairlines. With nothing selected the column is plain black.

### Memory row
A square mark in a 22px gutter, the sentence, then one line of metadata. The mark is 8px: cyan for a fact, orange for a fact under 50% confidence, outlined for a raw episode, dashed for a fact no longer valid. A withdrawn memory is struck through.

### Sections and tables
A titled section sits on the ground itself under a lowercase heading; space separates it, not a box. Tables have hairline row dividers, `dim` headers and no outer border.

### Tag chips
Square, outlined, muted, with a small count; selected turns cyan.

### Motion
Colour changes take about 150ms, a tile responds to press in 120ms, content fades in over 200ms and the context column slides in about 300ms. Loops only signal work in progress (loading bar, skeleton, pulsing mark). Reduced motion stops all of it.

## Do's and Don'ts

### Do:
- **Do** show where a claim came from next to the claim.
- **Do** keep tiles flat, square and filled with one colour.
- **Do** keep remembered sentences at reading size in lists; save the large setting for the opened memory.
- **Do** separate rows and sections with space and `border` hairlines.
- **Do** make forget and retract look different from purge.
- **Do** use `field` for the edge of anything a person types into.
- **Do** check contrast in both themes and on the cyan flood.

### Don't:
- **Don't** put a border, radius, gradient or shadow on a tile.
- **Don't** add icons to the navigation list or to stat tiles.
- **Don't** wrap list rows or sections in cards; boxes are for tiles, sources and floating surfaces.
- **Don't** set white text on a colour tile or on the flood.
- **Don't** set uppercase tracked labels or a kicker above a heading.
- **Don't** load fonts, scripts or images from another server.
