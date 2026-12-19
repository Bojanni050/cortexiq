---
version: 1
slug: "internal-webui-static-index-html"
primary_target: "internal/webui/static/index.html"
related_targets: ["internal/webui/static/app.css","internal/webui/static/app.js"]
---

## Scope

The embedded dashboard (`internal/webui/static`). Mode: Operate. Redesign 19 December 2026, replacing the category-standard dashboard of 18 December (too generic). Every function stays, as do the name, the brain mark, English UI copy, no external requests, three columns and dark as the base.

## Audience and job

One developer who opens the dashboard to read what is new, to decide what waits and to follow connections. Asked for totals on the overview page.

## Direction contract

THESIS: A metro screen: type and flat colour are the interface. Refuses bordered cards, icon chrome and one quiet accent on grey.

OWN-WORLD: Pure black ground, square flat tiles in cyan, magenta, lime and orange, white Segoe as ink, giant light lowercase headlines, zero radius, gradient or shadow. Light theme is the same on white.

STORY: See how much the memory holds; see what waits; read what is new; open one and let it flood cyan with its sources.

FIRST VIEWPORT: Left, a text-only navigation list in large light lowercase, current page cyan. Middle, a giant lowercase page title, a totals tile grid, then waiting tiles (magenta contradictions, lime hypotheses, orange finished goals) and the first waiting rows. Because the user asked for totals here, recent facts sit below the fold, with the newest one already open in the context column. Right, the context column, cyan while a memory is open.

FORM: dealt challenger digital-design-canon-metro-typographic-tiles, chosen by the user; code-led. seed: e2ec5f6801974d7b

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
