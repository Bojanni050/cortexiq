---
name: CortexIQ
description: A quiet, dense developer dashboard for reading and correcting what an agent remembers.
colors:
  bg: "#111111"
  bg-soft: "#0a0a0a"
  panel: "#171717"
  panel-2: "#1f1f1f"
  panel-3: "#2a2a2a"
  border: "#262626"
  border-2: "#383838"
  field: "#6e6e6e"
  fg: "#ededed"
  fg-2: "#d4d4d4"
  muted: "#a3a3a3"
  dim: "#999999"
  accent: "#3ecf8e"
  accent-ink: "#05231a"
  link-blue: "#62b0ff"
  red: "#ff7b72"
  yellow: "#f0a84b"
  accent-soft: "rgba(62, 207, 142, 0.12)"
  accent-line: "rgba(62, 207, 142, 0.55)"
  hover: "rgba(255, 255, 255, 0.045)"
  hover-2: "rgba(255, 255, 255, 0.085)"
  scrim: "rgba(0, 0, 0, 0.66)"
  light-bg: "#ffffff"
  light-bg-soft: "#fafafa"
  light-panel: "#fafafa"
  light-panel-2: "#f3f3f3"
  light-panel-3: "#e9e9e9"
  light-border: "#e8e8e8"
  light-border-2: "#d4d4d4"
  light-field: "#858585"
  light-fg: "#171717"
  light-fg-2: "#333333"
  light-muted: "#565656"
  light-dim: "#616161"
  light-accent: "#087443"
  light-accent-ink: "#ffffff"
  light-link-blue: "#005bb0"
  light-red: "#b3261e"
  light-yellow: "#8a4a05"
  brand-plate: "#eef1fa"
typography:
  headline:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "24px"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  figure:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "24px"
    fontWeight: 600
    lineHeight: 1.15
    letterSpacing: "-0.02em"
    fontFeature: "\"tnum\""
  lead:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "17px"
    fontWeight: 600
    lineHeight: 1.5
  title:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 600
  read:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.55
  body:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.55
  control:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "13.5px"
    fontWeight: 400
  meta:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "12.5px"
    fontWeight: 400
  label:
    fontFamily: "Segoe UI Variable Text, Segoe UI, ui-sans-serif, system-ui, sans-serif"
    fontSize: "12px"
    fontWeight: 500
  mono:
    fontFamily: "ui-monospace, Cascadia Code, JetBrains Mono, Consolas, monospace"
    fontSize: "12px"
rounded:
  xs: "4px"
  sm: "6px"
  md: "8px"
  pill: "999px"
spacing:
  xs: "6px"
  sm: "10px"
  md: "16px"
  lg: "28px"
  xl: "32px"
components:
  button:
    textColor: "{colors.fg}"
    typography: "{typography.control}"
    rounded: "{rounded.sm}"
    padding: "7px 15px"
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.sm}"
    padding: "7px 15px"
  button-danger:
    textColor: "{colors.red}"
    rounded: "{rounded.sm}"
    padding: "7px 15px"
  row-action:
    textColor: "{colors.muted}"
    typography: "{typography.meta}"
    rounded: "{rounded.xs}"
    padding: "3px 10px"
  input:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    padding: "8px 12px"
  nav-item:
    textColor: "{colors.muted}"
    rounded: "{rounded.sm}"
    padding: "5px 8px"
  nav-item-active:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.fg}"
  stat-tile:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.md}"
    padding: "12px 14px"
  source-card:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.md}"
    padding: "11px 13px"
  tag-chip:
    textColor: "{colors.muted}"
    typography: "{typography.meta}"
    rounded: "{rounded.pill}"
    padding: "2px 9px"
---

# Design System: CortexIQ

## Overview

**Creative North Star: "The Quiet Instrument"**

The category standard for developer tools, played straight at Linear and Vercel craft level: a quiet, dense, dark dashboard. The person is checking what an agent remembers, often next to code, so the remembered text and its provenance carry the screen and the chrome stays neutral. Dark is the base; the light theme is the same system on white.

**Key Characteristics:**
- Neutral near-black surfaces separated by hairlines and small tonal steps.
- One green, for position, the main action and the fact dot.
- Every daily page is its own entry in the sidebar; nothing is hidden behind a theme or a metaphor.
- Memories are list rows with hairlines; only counts and sources get a box.
- System type, sentence case, nothing loaded from outside.

Themed visual worlds and hidden navigation are rejected.

## Colors

A grey scale with no hue, one green accent, and a few colours that only carry meaning. Unprefixed tokens are the dark theme; `light-` tokens are the light theme (`html[data-theme="light"]`). Every pair below swaps one for one.

### Primary
- **Position Green** (`accent`, `light-accent`): the active sidebar icon, count badges, the primary button, focus, the fact dot and confidence bar, and the "current" state of a run or goal. `accent-soft` fills badges and the highlighted palette row; `accent-ink` is the text on solid green.

### Secondary
- **Link Blue** (`link-blue`): text links, "View all" actions, the selected tag filter, and the completed or testing state.

### Neutral
- **Ground** (`bg`, `bg-soft`): the page; the sidebar and context column sit one step darker (lighter theme: off-white).
- **Panels** (`panel`, `panel-2`, `panel-3`): stat tiles, inputs, dialogs and source cards; then the active sidebar item and boxes inside a panel; then hover inside those.
- **Hairlines** (`border`, `border-2`): row and section dividers; then control outlines and popover edges.
- **Field Edge** (`field`): the outline of inputs and selects, kept at 3:1 on the page and on a panel.
- **Ink** (`fg`, `fg-2`, `muted`, `dim`): all four carry text.
- **Brand Plate** (`brand-plate`): the light square behind the brain mark, in both themes.

### State
- **Red** (`red`): destructive actions, withdrawn or rejected, errors.
- **Amber** (`yellow`): pending, low confidence, work in progress.

The graph has its own categorical series for namespaces and relations (defined in `app.js`); those colours identify data series and are not interface colours.

### Named Rules
**The One Green Rule.** Green marks where you are, what to do next, or what the system holds as true. If it only decorates, remove it.

**The Mark And Word Rule.** State is a coloured dot followed by a word, never colour alone and never a filled pill.

**The Contrast Rule.** Text holds 4.5:1 on every ground and panel in both themes.

## Typography

**Body Font:** Segoe UI Variable Text (with Segoe UI, system-ui)
**Display Font:** Segoe UI Variable Display (falls back to the body stack)
**Mono Font:** ui-monospace (with Cascadia Code, JetBrains Mono, Consolas)

**Character:** The reader's own system type, set small and tight. Hierarchy comes from weight and colour more than from size.

### Hierarchy
- **Headline** (600, 24px, 1.2): the page title. 27px up to 860px.
- **Figure** (600, 24px, tabular): the number in a stat tile.
- **Lead** (600, 17px, 1.5): the opened memory in the context column.
- **Title** (600, 15px): section headings.
- **Read** (400, 15px, 1.55, max 72ch): every remembered sentence and every generated answer.
- **Body** (14px, 1.55): default text and table cells. **Control** (13.5px): buttons and navigation.
- **Meta** (12.5px) and **Label** (12px, 500): row metadata, table headers, field and navigation group labels.
- **Mono** (12px, `dim`): ids, refs and clocks.

### Named Rules
**The One Size Rule.** A remembered sentence has the same size wherever it is listed.

**The Sentence Case Rule.** Headings and labels are sentence case, with no eyebrow above a heading.

**The Verbatim Rule.** A stored memory is plain pre-wrapped text. Markdown rendering is for generated text only.

## Layout

Three columns: sidebar (224px), content (32px side padding) and context (420px, 520px from 1601px, resizable down to 320px). The content column has a sticky header with the title, a one-line subtitle and, for areas with several pages, a row of text tabs. Sidebar and context column have their own scroll and stay in view.

Rhythm is compact: 10px between stat tiles (three across), 18px under a toolbar, 28px between sections, 10 to 11px above and below a row.

- From 1361px the context column can be collapsed to nothing; pages with no row detail drop it.
- Up to 1360px it is a slide-over with a scrim.
- 861px to 1000px: the sidebar becomes a 60px icon strip.
- Up to 860px: one column; the sidebar becomes a bar on top with all entries as wrapping text buttons, and the subtitle is hidden.
- Up to 600px a result's score moves under its text; narrow lists stack each row into a block.
- On coarse pointers and up to 860px, controls are at least 44px tall.

The server-rendered pages (sign-in, memoryspaces, account, administrator) share the palette and follow the operating system's theme. Their geometry is their own and is not part of this system.

## Elevation & Depth

Flat at rest. Depth comes from tonal steps and hairlines. A shadow appears only on what floats: dialog, command palette, popover, graph panel and tooltip, toast and the slide-over context column.

### Shadow Vocabulary
- **Pop** (`box-shadow: 0 16px 48px rgba(0,0,0,0.6), 0 0 0 1px` in `border-2`; light theme `0 16px 40px rgba(0,0,0,0.16)` with the same ring): the only shadow in the system.

### Named Rules
**The Floating Only Rule.** If it does not sit above other content, it has no shadow.

## Shapes

Small, even corners: 4px for row actions and list options, 6px for controls and sidebar items, 8px for tiles, cards, dialogs and toasts. Fully round for dots, tag chips, count badges and confidence bars. Edges are 1px hairlines.

## Components

Refined and restrained: outlined at rest, a tonal fill on hover, a 2px green focus outline offset by 2px.

### Buttons
- **Shape:** 6px corners, 1px `border-2` outline, no fill, 7px by 15px.
- **Primary:** solid green with `accent-ink`, semibold; brightens slightly on hover.
- **Danger:** red text on a red-tinted outline; a faint red fill on hover.
- **Row action:** smaller (4px, 3px by 10px, muted). In the fact and episode lists they appear on hover, focus or selection, and are always visible without hover.
- **Press:** every button moves down 1px. Disabled drops to about half opacity.

### Inputs / Fields
`panel` fill, `field` outline, 6px. Focus turns the outline green with a 3px soft green ring. The namespace select in the sidebar has no fill.

### Navigation
- **Sidebar:** Overview, then Memory (Facts, Episodes), Ask (Recall, Reflect), Explore (Graph, Timeline), Manage (Review with a count, System). Muted text with a 15px line icon; active is `fg`, semibold, on `panel-2`, with a green icon.
- **Tabs:** plain text with a 2px `fg` underline on the active page.
- **Quick jump:** `Ctrl K` / `Cmd K` opens a command palette with a green highlighted row.

### Stat tiles
`panel` with a hairline and 8px corners: the figure above a muted label. Clickable tiles lighten and strengthen the outline on hover.

### Memory row (signature)
A dot in a 22px gutter, the sentence, then one line of metadata. The dot is 8px: green for a fact, amber for a fact under 50% confidence, an open ring for a raw episode, a dashed ring for a fact no longer valid. A withdrawn memory is struck through.

### Context column (signature)
The opened memory large and unboxed, then its sources as bordered cards, then a two-column metadata grid with hairlines. Previous and next buttons step through the list.

### Sections and tables
A titled section sits on the ground itself; space separates it, not a box. Tables have hairline row dividers, `dim` headers and no outer border.

### Tag chips
Outlined, round, muted, with a small count; selected turns blue.

### Motion
Colour and border changes take about 150ms; content fades in over 200ms; the context column slides in about 300ms. Loops only signal work in progress (loading bar, skeleton, pulsing dot). Reduced motion stops all of it.

## Do's and Don'ts

### Do:
- **Do** show where a claim came from next to the claim.
- **Do** separate rows and sections with space and `border` hairlines.
- **Do** make forget and retract look different from purge.
- **Do** use `field` for the edge of anything a person types into.
- **Do** check contrast in both themes.

### Don't:
- **Don't** wrap list rows or sections in cards; boxes are for stat tiles, source cards and floating surfaces.
- **Don't** express state as a filled or tinted pill.
- **Don't** add decorative gradients, blur or shadows on surfaces at rest.
- **Don't** set uppercase tracked labels.
- **Don't** load fonts, scripts or images from another server.
