# Note: lessons from memhole

> Status: research note, not a design. Written 2026-12-11 after reading the
> README, `docs/REFERENCE.md` and `docs/BENCHMARKS.md` of `nanafy/memhole`.
> Nothing here is decided. The memhole source (`core/`) was not read.

## What memhole is

A local-first, single-user memory for coding agents (Claude Code, Codex, pi,
opencode). It stores every chat turn verbatim in SQLite, with no LLM at write
time, and lets the asking agent do the reasoning at read time. Search is
dense (EmbeddingGemma-300M) plus BM25, fused with RRF, then a small
cross-encoder. License: PolyForm Noncommercial (paid above 100 people or
$1M revenue). **Take ideas, not code.**

## Limits of this reading

- The numbers (80/90 against 73, recall@k, "42.1% to 98.6%") are memhole's
  own. The 98.6% rests on 18 questions that single search had failed, so it
  shows the direction, not a rate. Their own docs say single-shot retrieval
  cannot rank systems.
- Single-user and local. No namespaces, goals, failures or multi-tenant
  concerns, which is where CortexIQ differs.

## Already have (checked in code, so no work)

- **Hybrid retrieval.** Vector plus BM25 (`pg_textsearch`, migration 00061),
  RRF fusion (`fuseArmsWeighted`, `defaultRRFK = 60`), cross-encoder rerank
  (`recall.go` `rerank`), failure-safe and counted in
  `recall_rerank_requests_total`.
- **Raw episodes as the source of truth**, immutable, with `fact_sources`
  linking each fact to its episodes. CortexIQ differs from memhole only in
  that it *also* consolidates into facts.
- **Time-aware recall** (`as_of`, `known_from/to`, `from/to`), which memhole
  lacks.
- **A way to measure.** `eval recall`, `--rrf-k`, `design-longmemeval.md`.

## Worth taking, in order

### 1. Read-time follow-up: let the agent keep searching (built 2026-12-11, not yet measured)

memhole's `memory_search` returns, with the hits, a directive: rephrase toward
what the evidence says, walk the timeline, collect every candidate before
judging which qualify. Without it an agent answers after one search.

For CortexIQ: `recall` returns a bare JSON list (`mcp_tools_memory.go`
`recall` handler). Add an opt-in `depth: "deep"` that (a) widens `limit`
and (b) appends a short instruction block to the response. No new LLM call,
no schema change. This is the same idea as `note-everos-lessons.md` item 3
(multi-round) but done by the caller instead of by a server-side decider, so
it costs nothing on our side.

Done when: on the LongMemEval multi-session and temporal categories (the
weakest in memhole's table too), a run with `depth: deep` answers more
questions than the same run without it, with the same answer model. If it
does not, drop it.

### 2. `zoom`: expand a hit into its surroundings (built 2026-12-11)

memhole's `memory_zoom` returns the full hit plus the turns around it in the
same session, in time order. CortexIQ has `recall` and `reflect` but no tool
that turns a hit id into context. A fact whose wording is clipped, or an
episode that is half a thought, cannot be read in full without another
search.

For CortexIQ: a read-only `zoom` tool.
- Input: `episode_id` or `fact_id`, optional `window` (default 3).
- Fact: return the fact, its `fact_sources` episodes, and for each the
  neighbouring episodes in the same namespace ordered by `occurred_at`.
- Episode: the episode and `window` episodes before and after it by
  `occurred_at` in the same namespace, plus any facts that cite it.
- Respect namespace authorisation exactly as `recall` does
  (`internal/brain/authz.go`); a hit id from another namespace must not
  resolve.

Open question: episodes have no session or sequence column (migration 00004),
only `namespace_id` and `occurred_at`. Neighbours by time within a namespace
are an approximation; two writers in the same namespace will interleave. If
that proves too noisy, a `session_key` on episodes is the follow-up, not part
of this item.

Done when: an agent can go from any `recall` hit to its full context in one
call, covered by an integration test that proves a foreign-namespace id is
refused.

### 3. `about`: look up one identifier across memory (built 2026-12-11 as `recall` with `match=exact`)

memhole's `memory_about` takes a file, `file.ts:127`, a ticket or a PR and
returns the turns that discussed it plus git history. The keyword arm already
matches such strings exactly, but the agent must guess a query.

For CortexIQ: the git part does not belong in a server. Take the cheap half:
an `about` tool that runs the keyword arm only, on the exact identifier, and
returns episodes and facts newest-first with dates. It could also be
`recall` with a `match: "keyword"` and `sort: "recent"` option. Prefer the
option, to avoid a fourth read tool.

Done when: asking for a ticket id or file path returns every episode that
contains it, ordered by date, without the vector arm diluting it.

## Worth considering later

- **Session-start and post-compaction hooks.** memhole re-injects the
  previous session's timeline at start, and after a compaction it hands back
  the searches the summary dropped. CortexIQ's equivalent is a hook script
  per client (Bo's own `require-remember.js` already enforces the write side).
  This is client-side tooling, not server work; do it in `integrations/`,
  after 1 to 3 prove useful.
- **Repeat detection.** Same request in three or more sessions becomes an
  offer to save a rule. CortexIQ has `list_patterns`; check whether it
  already covers this before building anything.
- **Secret blanking on ingest.** memhole blanks known secret formats in tool
  output. CortexIQ's `remember` guidance says never to store secrets, but
  nothing enforces it server-side. Worth a small check on `remember` input.

## Not worth taking

- **No write-time LLM.** It is the core of memhole's design and the opposite
  of CortexIQ's consolidation. The two answer different questions (what was
  said versus what do we know). Dropping consolidation would lose
  contradictions, goals, hypotheses and the mental models.
- **Local-only, no account.** CortexIQ is a hosted multi-tenant service.
- **Their benchmark claims.** Do not cite them; run our own
  (`design-longmemeval.md`).

## Correction to the first read

An earlier chat summary suggested hybrid search plus reranking as the
cheapest win. That was wrong for this repo: it already has both. The real
gaps are the three tools above.
