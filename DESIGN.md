---
name: CortexIQ
description: A night star atlas for reading what an agent remembers.
colors:
  bg: "#101a33"
  bg-soft: "#0c1429"
  panel: "#16223f"
  panel-2: "#1c2a4b"
  panel-3: "#263660"
  border: "#243256"
  border-2: "#3b4b78"
  fg: "#e8ecf6"
  fg-2: "#cbd3e8"
  muted: "#a5b0cd"
  dim: "#95a1c2"
  star-gold: "#f0c46c"
  accent-ink: "#14182a"
  source-teal: "#7fc4c0"
  green: "#7fd0a4"
  red: "#f4938a"
  yellow: "#eba573"
  blue: "#8ebaf0"
  purple: "#b9a6ea"
  light-bg: "#f5f7fc"
  light-bg-soft: "#e9edf7"
  light-panel: "#ffffff"
  light-panel-2: "#eaeef8"
  light-panel-3: "#dce2f2"
  light-border: "#d8deee"
  light-border-2: "#b9c2dc"
  light-fg: "#131b33"
  light-fg-2: "#2c3757"
  light-muted: "#4a5475"
  light-dim: "#555f80"
  light-star-gold: "#7d5200"
  light-source-teal: "#146363"
  light-green: "#0f6a45"
  light-red: "#a62c25"
  light-yellow: "#8c4410"
  light-blue: "#1b5596"
  light-purple: "#57409c"
  brand-plate: "#eef1fa"
typography:
  headline:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "34px"
    fontWeight: 300
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  figure:
    fontFamily: "Segoe UI Variable Display, Segoe UI, system-ui, sans-serif"
    fontSize: "30px"
    fontWeight: 300
    lineHeight: 1.15
  lead:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "19px"
    fontWeight: 400
    lineHeight: 1.55
  title:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "17px"
    fontWeight: 600
  read:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "16.5px"
    fontWeight: 400
    lineHeight: 1.6
  body:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "14.5px"
    fontWeight: 400
    lineHeight: 1.6
  control:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "13.5px"
    fontWeight: 400
  meta:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "12.5px"
    fontWeight: 400
  mono:
    fontFamily: "ui-monospace, Cascadia Code, JetBrains Mono, Consolas, monospace"
    fontSize: "12px"
rounded:
  xs: "6px"
  sm: "8px"
  md: "10px"
  dialog: "14px"
  pill: "999px"
spacing:
  xs: "6px"
  sm: "10px"
  md: "16px"
  lg: "28px"
  xl: "48px"
components:
  button:
    textColor: "{colors.fg}"
    typography: "{typography.control}"
    rounded: "{rounded.sm}"
    padding: "7px 15px"
  button-primary:
    backgroundColor: "{colors.star-gold}"
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.sm}"
    padding: "7px 15px"
  button-danger:
    textColor: "{colors.red}"
    rounded: "{rounded.sm}"
    padding: "7px 15px"
  input:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.fg}"
    rounded: "{rounded.sm}"
    padding: "8px 12px"
  nav-item:
    textColor: "{colors.muted}"
    rounded: "{rounded.sm}"
    padding: "9px 8px"
  nav-item-active:
    textColor: "{colors.star-gold}"
  source-quote:
    backgroundColor: "{colors.panel-2}"
    textColor: "{colors.fg}"
    rounded: "{rounded.md}"
    padding: "13px 15px"
---

# Design System: CortexIQ

## Overview

**Creative North Star: "The Night Atlas"**

Memories are points of different magnitude on a deep sky; their sources are lines. The person is reading and checking, often next to code, so remembered text is the loudest thing on the screen and everything around it steps back. Dark is the starting point; the light theme is the same chart printed by day.

**Key Characteristics:**
- Five areas on the left; the pages of the current area sit under the page title.
- Lists of memories are reading lists, not grids.
- Opening one memory turns the others down and shows its sources beside it.
- No card chrome: space and weight separate things.
- System fonts only, nothing loaded from outside.

## Colors

Deep blue neutrals, one warm accent and one cool line colour. Values without a prefix are the dark theme (`:root`); `light-` values are the light theme (`html[data-theme="light"]`).

- **Star gold** (`star-gold`): where you are (area, page), the main action, focus, and how sure a fact is. In the light theme the memory dots turn to ink (`--star`) and gold stays for selection and action.
- **Source teal** (`source-teal`): provenance lines and links.
- **Ground** (`bg`, `bg-soft`): page and navigation. **Panels** (`panel`, `panel-2`, `panel-3`): context column and selected row, then boxes inside it, then hover.
- **Ink** (`fg`, `fg-2`, `muted`, `dim`): all four carry text.
- **State** (`green`, `blue`, `yellow`, `red`, `purple`): a dot and a word.
- **Brand plate** (`brand-plate`): the light square behind the brain mark.

### Named Rules
**The Rare Gold Rule.** Gold marks position, action or confidence. If it decorates, it is wrong.

**The Mark And Word Rule.** State is never colour alone and never a filled pill.

**The Contrast Rule.** Every text colour holds 4.5 : 1 on every ground and panel in both themes (lowest computed: `dim` on `panel-3`, 4.6 dark).

## Typography

System stack (Segoe UI Variable where installed), monospace for ids, namespaces and refs. Sentence case throughout; no uppercase labels, no eyebrow above a heading.

- **Headline** (300, 34px): the page title, the one large element on a screen.
- **Lead** (19px): the opened memory in the context column.
- **Read** (16.5px, max 68ch): every remembered sentence and every generated answer.
- **Body** 14.5px, **control** 13.5px, **meta** 12.5px.

### Named Rules
**The One Size Rule.** A remembered sentence has the same size wherever it is listed.

**The Verbatim Rule.** A stored memory is plain pre-wrapped text. Markdown rendering is only for generated text.

## Layout

Three columns: navigation (208px), content (48px side padding) and context (432px, resizable).

- Up to 1360px the context column is a slide-over.
- 861px to 1000px: navigation collapses to icons.
- Up to 860px: one column, navigation on top.
- Up to 600px: a result's score moves under its text.

## Elevation & Depth

Flat. Tonal steps separate surfaces; a shadow (`--shadow-pop`) only on what floats: dialog, command palette, popover, toast, slide-over. No blur, glow or glass.

## Shapes

6px for small marks, 8px for controls, 10px for rows and quotes, 14px for dialogs. Fully round for dots and tag chips. No coloured edge on one side of a box.

## Components

### Memory line (signature)
A dot in a 30px gutter, the sentence, then one line of metadata. The dot: filled and 5 to 14px by confidence for a fact, an open ring for a raw episode, a dashed ring for a fact no longer valid. Recall results add how they were ranked to the metadata line.

### Context column (signature)
The memory large and unboxed, then its sources hung on one teal line with a point each, then metadata. Selected-row dimming uses `dim`, not opacity, so the rest stays readable.

### Buttons
Outlined at rest; one gold primary per view or dialog; red text and outline for purge and delete. Row actions in the fact and episode lists appear on hover, focus or selection, and always on touch.

### Navigation
Five areas (Memory, Ask, Map, Review, System) with icon and label; active is gold text on a soft gold fill. Sibling pages are text tabs with a gold underline. `Ctrl K` jumps anywhere.

### Sections and tables
A titled section sits on the ground itself. Tables have hairline row dividers and no box.

### Motion
Colour changes 150 to 200ms; the source line draws in 450ms when a memory opens. Reduced motion stops all animation.

## Do's and Don'ts

### Do:
- **Do** show where a claim came from next to the claim.
- **Do** keep one grid and one large element per screen.
- **Do** make forget and retract look different from purge.
- **Do** check 4.5 : 1 in both themes.

### Don't:
- **Don't** wrap list rows or sections in cards.
- **Don't** add pills, gradients, blur or uppercase labels.
- **Don't** load anything from another server.
- **Don't** spend gold on decoration.
