# Note: lessons from memhole

> Status: research note, not a design. Written 2026-12-11 after reading the
> README, `docs/REFERENCE.md` and `docs/BENCHMARKS.md` of `nanafy/memhole`.
> Nothing here is decided. The memhole source (`core/`) was not read.
> Updated 2026-12-12: items 1 to 3 built the same day; the "later" section
> re-checked against the code (secret blanking and the purge cascade were
> already covered; `list_patterns` does not cover repeats; passage-level
> rerank scoring added).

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
- **Secret redaction on write.** `write_filter.go`: `classifyWrite` runs
  before the embedding call; in warn mode with
  `CORTEXIQ_WRITE_FILTER_REDACT_SECRETS` the stored form has secrets replaced
  by `[REDACTED:label]` (`noise.Redact`), in strict mode the write is refused.
  Default is `off`, so this is config, not behaviour — production runs warn +
  redact. The earlier "nothing enforces it" line was wrong.
- **Purge cascade.** `purge.go` deletes an episode together with the facts
  that only exist because of it, their retractions, the `embedding_cache`
  rows keyed by their text, and the mental models citing them, in one
  transaction. Memhole's forget-cascade (follow copies into later chats via a
  hash trail) has no equivalent need here: CortexIQ episodes are written
  once by an explicit caller, not copied chat-to-chat by the harness.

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

Measured 2026-12-15, retrieval only (`eval longmemeval`, LongMemEval_S,
bge-m3, no reranker, 247 of 248 questions): all evidence sessions were among
the results for 88% at limit 10 and 96% at limit 30 (multi-session 88% to
97%, temporal 88% to 96%; none got worse). This does not settle the criterion
above, which needs an answer model. A haystack here is only about 79 stored
parts, so 30 of them is a large share of it.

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

- **Transcript auto-capture via hooks — the largest remaining gap.**
  Memhole's core is not its search but its ingest: harness hooks index after
  every reply, including what another agent was told, and tool output is
  stored but kept out of search. CortexIQ only stores what an agent writes
  explicitly via `remember` (plus Hermes `sync_turn` in `integrations/`);
  there is no Claude Code or Codex hook. Client-side tooling, not server
  work, so it belongs in `integrations/`:
  - SessionStart: inject the previous session's timeline (`recall` recent,
    or `zoom` on the last episode).
  - Stop/PostToolUse: write new turns as episodes, idempotent via
    `external_key` on session + turn hash. The write filter already
    redacts secrets and rejects terminal noise on this path.
  - PreCompact: hand back the searches the summary is about to drop, as
    memhole does.
  A `session_key` on episodes (migration) is the natural follow-up: it
  makes `zoom` neighbours exact instead of "same namespace by time" and
  gives the hook a stable idempotency key. Cheap version first; measure
  noise in consolidation before keeping it.
- **Repeat detection.** Same request in three or more sessions becomes an
  offer to save a rule. Correction, checked 2026-12-12: `list_patterns`
  does **not** cover this. Patterns are consolidated regularities over
  facts (`storePattern` in `pattern.go`, fed by `source_fact_ids`), not
  repeated user requests, and their history (2,824 unread rows) warns
  against building another write-only surface. Worth having only after
  hook capture provides transcript volume, and only with a reader.
- **Passage-level rerank scoring.** Memhole cuts long turns into ~1,800
  character chunks, collapses hits to parent documents, and scores a long
  turn on the passage that matched the question (`memory_rerank` does this
  explicitly). CortexIQ has no chunk model on purpose: a needle deep in a
  long episode drowns in the whole-text average. No schema change needed
  to try the cheap half — split passages only inside the rerank step and
  score the best fragment. First measure the episode length distribution;
  if everything is short, this is a non-issue.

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

Two more corrections from the 2026-12-12 re-check, same shape: the "secret
blanking" item assumed nothing enforces it server-side — `write_filter.go`
already does, gated by config — and the "check whether `list_patterns`
covers repeats" item left the answer open. It does not: patterns are
fact-derived regularities, repeats are user requests. When a later note
says "check whether X already covers Y", the check is the work; do not
carry the open question forward as if it were still open.
