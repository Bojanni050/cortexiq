---
name: CortexIQ
description: A calm, precise ledger for auditing what an agent remembers.
colors:
  bg: "#080c0b"
  bg-soft: "#0c1210"
  panel: "#111916"
  panel-2: "#16201c"
  panel-3: "#1d2a25"
  border: "rgba(176, 212, 195, 0.10)"
  border-2: "rgba(176, 212, 195, 0.20)"
  fg: "#eef4f0"
  fg-2: "#c7d4cc"
  muted: "#8fa398"
  dim: "#607369"
  verified-teal: "#3db896"
  olive: "#9fb053"
  green: "#45ca9c"
  red: "#e87c73"
  yellow: "#ddb35a"
  blue: "#6aaed4"
  purple: "#a58fd8"
  light-bg: "#f4f6f1"
  light-bg-soft: "#fafbf8"
  light-panel: "#ffffff"
  light-panel-2: "#eff3ec"
  light-panel-3: "#e4ece2"
  light-border: "rgba(20, 44, 33, 0.095)"
  light-border-2: "rgba(20, 44, 33, 0.18)"
  light-fg: "#121c17"
  light-fg-2: "#32423a"
  light-muted: "#586960"
  light-dim: "#7f9086"
  light-verified-teal: "#147a63"
  light-olive: "#7b8936"
  light-green: "#0f8a63"
  light-red: "#c1493f"
  light-yellow: "#a1721c"
  light-blue: "#266b8d"
  light-purple: "#6f58a8"
typography:
  headline:
    fontFamily: "ui-sans-serif, Inter, Segoe UI Variable, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "22px"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.028em"
  title:
    fontFamily: "ui-sans-serif, Inter, Segoe UI Variable, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "14.5px"
    fontWeight: 650
    letterSpacing: "-0.01em"
  body:
    fontFamily: "ui-sans-serif, Inter, Segoe UI Variable, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "14.5px"
    fontWeight: 400
    lineHeight: 1.58
  control:
    fontFamily: "ui-sans-serif, Inter, Segoe UI Variable, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "13.5px"
    fontWeight: 550
  label:
    fontFamily: "ui-sans-serif, Inter, Segoe UI Variable, Segoe UI, system-ui, -apple-system, Roboto, sans-serif"
    fontSize: "11px"
    fontWeight: 650
    letterSpacing: "0.08em"
  mono:
    fontFamily: "ui-monospace, JetBrains Mono, Cascadia Code, Consolas, monospace"
    fontSize: "12.5px"
    letterSpacing: "-0.01em"
rounded:
  xs: "8px"
  sm: "10px"
  quote: "12px"
  md: "16px"
  dialog: "18px"
  pill: "999px"
spacing:
  xs: "6px"
  sm: "8px"
  md: "12px"
  lg: "18px"
  xl: "28px"
components:
  button:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.fg}"
    typography: "{typography.control}"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
  button-hover:
    backgroundColor: "{colors.panel-3}"
  button-primary:
    backgroundColor: "{colors.verified-teal}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
  button-danger:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.red}"
    rounded: "{rounded.sm}"
    padding: "8px 14px"
  input:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    padding: "9px 12px"
  nav-item:
    textColor: "{colors.muted}"
    rounded: "{rounded.sm}"
    padding: "7.5px 10px"
  nav-item-active:
    textColor: "{colors.fg}"
  badge:
    textColor: "{colors.muted}"
    rounded: "{rounded.pill}"
    padding: "2px 9px"
  card:
    backgroundColor: "{colors.panel}"
    rounded: "{rounded.md}"
    padding: "16px 18px"
  source-quote:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.quote}"
    padding: "14px 15px"
---

# Design System: CortexIQ

## Overview

**Creative North Star: "The Audit Ledger"**

The dashboard is a ledger of what an agent believes. Every entry can be traced to where it came from, a correction stays visible as a correction, and nothing disappears quietly. The person reading it is checking, not admiring: the interface is calm and precise, carries long passages of text comfortably, and spends colour only where something is selected, active or at risk.

The incumbent form is a three-column workbench: navigation, the list, and a context column that shows the sources behind whatever is selected. It comes in a dark theme (a green-black) and a light theme (an off-white), with the same roles in both.

**Key Characteristics:**
- Sources sit beside the claim, in the context column.
- Neutral at rest; teal marks selection, the one main action and links.
- Depth comes from tonal steps and thin borders.
- System fonts only, monospace for ids, namespaces and refs.
- Reversible and irreversible actions never look alike.

## Colors

A green-tinted neutral ramp with one teal accent, an olive companion, and a small set of state colours. Frontmatter values without a prefix are the dark theme (`:root`); `light-` values are the light theme (`html[data-theme="light"]`).

### Primary
- **Verified Teal** (`verified-teal`): selection (row, nav item, command palette), the main action, links, focus borders and the confidence bar.

### Secondary
- **Olive** (`olive`): tag filtering, and the far end of the teal gradients in the incumbent code.

### State
- **Green, Blue, Yellow, Red** (`green`, `blue`, `yellow`, `red`): status badges. Green is active, confirmed or running; blue is completed or testing; yellow is pending or proposed; red is rejected, abandoned, errors and destructive actions. Red is the only state colour a button takes.
- **Purple** (`purple`): defined as a token for categorical marks.

### Neutral
- **Ground** (`bg`, `bg-soft`): page and side columns.
- **Panels** (`panel`, `panel-2`, `panel-3`): content, then raised or header, then hover.
- **Lines** (`border`, `border-2`): dividers, then control outlines.
- **Ink** (`fg`, `fg-2`, `muted`): primary text, secondary text, supporting text.
- **Dim** (`dim`): incumbent colour for uppercase labels and hints. Below AA, see the rule.

### Named Rules
**The Rare Teal Rule.** Teal means "this is selected, active or the thing to do". If it decorates, it is wrong.

**The Dim Is Not Text Rule.** `dim` measures 3.0 to 3.9 : 1 and must not carry text in new work; use `muted` (5.2 : 1 or better in both themes). Existing table headers, section labels, metadata terms and hints still use it: a known defect.

**The Known Contrast Defects Rule.** Also below 4.5 : 1 today, and not to be copied: white on the primary button in the dark theme (about 2.5 : 1), and in the light theme `olive` (3.4 to 3.8), `yellow` (3.8 to 4.3), `green` (3.9 to 4.3) and `red` on `panel-2` (4.4) as small text.

## Typography

**Body Font:** the system sans stack (Inter or Segoe UI Variable where installed)
**Mono Font:** the system monospace stack (JetBrains Mono or Cascadia Code where installed)

**Character:** quiet and utilitarian. Hierarchy comes from weight and size in a narrow range, so that remembered text stays the loudest thing on the screen. No font is downloaded.

### Hierarchy
- **Headline** (700, 22px, 1.2): the page title in the top bar; 18.5px on narrow screens.
- **Title** (650, 14.5px): card and panel headings.
- **Body** (400, 14.5px, 1.58): remembered text and explanations; supporting sentences capped near 72ch.
- **Control** (550, 13.5px): buttons and navigation.
- **Label** (650, 11px, uppercase, tracked): table headers and context section heads only.
- **Mono** (12.5px): ids, namespaces, refs, model names.

### Named Rules
**The Verbatim Rule.** A stored memory is shown as plain pre-wrapped text. Rendering it as markup can drop parts of the record. Markdown rendering is for generated text (reflect answers, mental models).

**The Tabular Numbers Rule.** Counts, percentages and times that are compared use `font-variant-numeric: tabular-nums`.

## Layout

A grid of three columns: navigation (268px), content (fluid) and context (432px; 600px from 1601px, resizable). Content pads 28px at the sides. Lists are tables inside a single panel, 12px by 16px per cell, with long text wrapping up to 760px.

- Up to 1360px the context column becomes a slide-over with a scrim.
- 861px to 1000px: navigation collapses to a 76px icon rail.
- Up to 860px: one column, navigation becomes a horizontally scrolling strip, padding 16px.
- Narrow lists stack each row into a block and drop the header.

## Elevation & Depth

Depth is tonal: ground, panel, panel-2, panel-3, separated by 1px borders. New work adds a shadow only to something that floats above the page: dialog, command palette, slide-over, popover, toast.

The incumbent code goes further: cards and tables carry a soft shadow, the side columns and top bar are translucent with blur, the page ground has two faint radial glows and a dot grid, and the primary button and some tiles glow or lift on hover. That is recorded here as existing behaviour, not as a pattern to extend.

### Shadow Vocabulary
- **Floating** (`--shadow-pop`): dialogs, popovers, toast, slide-over.
- **Resting** (`--shadow`, `--shadow-sm`): incumbent on cards and tables.

### Named Rules
**The Tone Before Shadow Rule.** If a surface can be separated with the next tonal step and a border, it gets no shadow.

## Shapes

Gently rounded rectangles: 8px for row actions, 10px for controls, 12px for quotes and metadata blocks, 16px for cards, 18px for dialogs. Fully round only for pills (badges, tag chips) and status dots. Borders are 1px. A 3px teal edge on the left marks the lead item (the opened memory, a quotation).

## Components

Restrained until asked: neutral at rest, with colour appearing for selection, the main action or danger.

### Buttons
- **Shape:** 10px radius, 8px by 14px; row actions are smaller, 8px radius.
- **Default:** `panel-2` with a `border-2` outline; hover steps to `panel-3`.
- **Primary:** teal (a teal-to-olive gradient in the code), one per view or dialog.
- **Danger:** red text and a red-tinted outline for purge and delete. Retract is neutral: it keeps a record.
- **Press / Focus:** 1px downward on press; 2px teal outline on keyboard focus.

### Inputs / Fields
- **Style:** `panel` background, 1px `border`, 10px radius.
- **Focus:** teal border with a 3px soft teal ring.

### Navigation
- Icon plus label, `muted` at rest. Active: soft teal fill, `fg` text, teal icon and a 3px bar on the left. Grouped as Memory, Knowledge and System. `Ctrl K` jumps anywhere.

### Badges and Tag Chips
- **Badge:** pill with a leading dot, tinted from its state colour; always carries the state as a word.
- **Tag chip:** neutral pill with a count; selected turns olive.

### Cards and Tables
- `panel` with a 1px border and 16px radius. Table header on `panel-2`. Hover tints the row; the selected row gets a soft teal fill and a teal left edge. Row actions sit at the end of the row.

### Context Column (signature)
The provenance column: the selected memory quoted in full with a teal left edge, a two-column metadata grid, then the facts or episodes it is linked to, each clickable. An empty or pending state says why it is empty.

### Dialogs and Feedback
- Native `dialog`, 18px radius, blurred backdrop, actions bottom right; `wide` (46rem) for reading a session back.
- Toast bottom right with a green or red left edge.
- Loading uses a thin progress line or skeleton bars; empty and error states are written sentences.

### Motion
Short and functional: 150ms for colour and border, about 200 to 360ms with `cubic-bezier(.22,.61,.36,1)` for panels and dialogs. Reduced motion currently stops only the panel, dialog, toast and confidence animations; new animation must respect it too.

## Do's and Don'ts

### Do:
- **Do** show where a claim came from next to the claim.
- **Do** keep stored memories verbatim and in `fg` on a panel.
- **Do** make forget and retract look different from purge, and ask for a reason where the API does.
- **Do** say when something is pending, stale or unverified, in words.
- **Do** check text contrast at 4.5 : 1 in both themes and keep everything reachable by keyboard.

### Don't:
- **Don't** use `dim` for text, or colour as the only sign of a state.
- **Don't** add gradients, glows, blur or hover lifts to new components.
- **Don't** load anything from another server: no CDN, web font or tracker.
- **Don't** spend teal on decoration.
