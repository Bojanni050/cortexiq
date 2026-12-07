# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primarily a developer who self-hosts CortexIQ and works with MCP agents (Claude Code, Cursor, Hermes and the like). The agent does most of the writing and reading; the person comes to the dashboard to check what the agent remembers and to put it right.

## Product Purpose

CortexIQ is persistent memory for AI agents: it stores observations, consolidates them into facts, relationships and patterns, and returns them to the agent in later sessions.

The main job of the dashboard is to inspect and correct that memory: see what is remembered, trace where it came from, and withdraw what is wrong. Success is that a developer can trust what their agent will recall, because anything wrong can be found and fixed.

Searching and reading back, watching the pipeline, and exploring the knowledge are supporting jobs.

## Positioning

Memory you can audit on your own server. Facts point back to the episodes they came from; a withdrawal keeps the old claim together with the reason; recall can answer what the system knew at an earlier moment.

## Operating Context

- Agents connect over MCP. The dashboard and JSON API are served from the same self-hosted server, protected by tokens.
- Typical workflows: browse episodes and facts, open the sources behind a fact, recall or reflect on a question, retract or purge a memory, review contradictions, hypotheses and goals, merge duplicate entity names, check consolidation runs and model settings.
- Consolidation runs in the background, so what was just stored may not be a fact yet.

## Capabilities and Constraints

- Open source (Apache 2.0), a fork of Stash by alash3al. The upstream hosted service is a different product.
- Self-hosted with Docker, on PostgreSQL with pgvector. Works with any OpenAI-compatible provider, or local embeddings through Ollama.
- The dashboard makes no external requests: scripts, brand assets and libraries are embedded in the server. No CDN, web fonts or trackers.
- One resource owner; not multi-user.
- Terms with a fixed meaning: episode (a raw, immutable observation), fact (consolidated from episodes), namespace, consolidation, recall, reflect, and the three ways to remove: forget, retract (keeps a record) and purge (hard delete).

## Brand Commitments

- The name CortexIQ and the existing brain mark (`internal/webui/static/brand/`).
- The interface and the documentation are in English.

## Evidence on Hand

- A working dashboard in `internal/webui/static/` and the documentation in `README.md` and `docs/`.
- A benchmark runner with an example dataset (`eval/benchmark/`).
- No testimonials, customer names, adoption figures or published benchmark results. Do not invent them.

## Product Principles

- Every claim is traceable to its source.
- Correcting is as easy as reading, and a correction leaves a record.
- Irreversible actions are clearly different from reversible ones.
- Say what is not known: pending, stale or unverified is shown as such.
- The data stays on the owner's server.

## Accessibility & Inclusion

WCAG 2.1 AA: contrast and keyboard operation, in both the light and the dark theme.
