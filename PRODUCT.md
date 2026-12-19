# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primarily a developer who self-hosts CortexIQ and works with MCP agents (Claude Code, Cursor, Hermes and the like). The agent does most of the writing and reading; the person comes to the dashboard to check what the agent remembers and to put it right.

Second: customers with an account on a CortexIQ that someone else runs. They sign in with a link sent by e-mail, make their own tokens and memoryspaces, paste the MCP configuration into their AI tool and check what it remembers, without installing anything. Signing up is built but switched off; until it is opened, the administrator creates the accounts.

## Product Purpose

CortexIQ is persistent memory for AI agents: it stores observations, consolidates them into facts, relationships and patterns, and returns them to the agent in later sessions.

The main job of the dashboard is to inspect and correct that memory: see what is remembered, trace where it came from, and withdraw what is wrong. Success is that a developer can trust what their agent will recall, because anything wrong can be found and fixed.

Searching and reading back, watching the pipeline, and exploring the knowledge are supporting jobs.

## Positioning

Agent memory you can audit. Facts point back to the episodes they came from; a withdrawal keeps the old claim together with the reason; recall can answer what the system knew at an earlier moment. Self-hosting or using a hosted instance is a choice, not the core of the claim.

## Operating Context

- Agents connect over MCP. The dashboard and JSON API are served from the same server. Agents and the API use tokens; account holders sign in to the dashboard with an e-mail link.
- Account holders land on an overview of their memoryspaces, each with its own page (`/spaces/<name>`), and manage tokens, memoryspaces and account deletion on the account page.
- Typical workflows: browse episodes and facts, open the sources behind a fact, recall or reflect on a question, retract or purge a memory, review contradictions, hypotheses and goals, merge duplicate entity names, check consolidation runs and model settings.
- Consolidation runs in the background, so what was just stored may not be a fact yet.

## Capabilities and Constraints

- Open source (Apache 2.0), a fork of Stash by alash3al. The upstream hosted service is a different product.
- Self-hosted with Docker, on PostgreSQL with pgvector. Works with any OpenAI-compatible provider, or local embeddings through Ollama.
- The dashboard makes no external requests: scripts, brand assets and libraries are embedded in the server. No CDN, web fonts or trackers.
- One instance has an administrator and, optionally, accounts. Each memoryspace is stored separately, and an account reaches only its own, except that the administrator can link their account to the default memoryspace.
- An account is limited to 1,000 memories, 200 LLM calls per day, 3 memoryspaces and 10 active tokens, unless the administrator marks it unlimited.
- Account holders do not get providers, models, prices or metrics. OAuth for hosted AI clients covers the administrator only; accounts connect with tokens.
- No billing or paid plans are built.
- Terms with a fixed meaning: memoryspace (a strictly separated store), episode (a raw, immutable observation), fact (consolidated from episodes), namespace, consolidation, recall, reflect, and the three ways to remove: forget, retract (keeps a record) and purge (hard delete).

## Brand Commitments

- The name CortexIQ and the existing brain mark (`internal/webui/static/brand/`).
- The dashboard and the documentation are in English. The public website is in Dutch and English.
- The dashboard is a metro screen: flat colour tiles, giant light lowercase headlines and a black ground, with the familiar three columns underneath. Chosen over the category-standard look, which read as generic (19 December 2026).

## Evidence on Hand

- A working dashboard in `internal/webui/static/` and the documentation in `README.md` and `docs/`.
- Draft website copy in Dutch (`docs/website-copy.md`) and English (`docs/website-copy.en.md`); drafts, not published claims.
- A benchmark runner with an example dataset (`eval/benchmark/`).
- No testimonials, customer names, adoption figures or published benchmark results. Do not invent them.

## Product Principles

- Every claim is traceable to its source.
- Correcting is as easy as reading, and a correction leaves a record.
- Irreversible actions are clearly different from reversible ones.
- Say what is not known: pending, stale or unverified is shown as such.
- The data stays on the server that runs CortexIQ, and one account never sees another's.

## Accessibility & Inclusion

WCAG 2.1 AA: contrast and keyboard operation, in both the light and the dark theme.
