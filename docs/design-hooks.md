# Design: transcript capture via client hooks

> Status: proposal — not implemented. Written 2026-12-12, following
> `docs/note-memhole-lessons.md` ("transcript auto-capture via hooks — the
> largest remaining gap"). Goal: what an agent was told in Claude Code or
> Codex lands in CortexIQ as episodes without the agent having to remember
> to write it. Non-goals: no server-side transcript reader, no plugin
> marketplace packaging, no blocking hooks.

## What already exists (and is honest)

The server contract needs nothing new:

- **Idempotent writes.** `external_key` is unique per namespace among live
  episodes; replaying identical content under the same key is a no-op
  decided before the embedding call (`RememberWithOutcome`, `episode.go`).
  A sweep can therefore re-read a transcript from scratch and stay cheap.
- **Provenance refs.** `external_refs` (max 16, normalised in
  `external.go`) are returned verbatim and readable via
  `ListEpisodesByRef`; `zoom` already surfaces them.
- **Write-side gates.** `write_filter.go` redacts secrets (warn + redact) or
  refuses them (strict) before the embedding; the social filter drops
  closers. A noisy capture path inherits both for free.
- **Hermes capture.** `integrations/hermes` already captures turns
  (`sync_turn`): user text by default, assistant text behind
  `CORTEXIQ_CAPTURE_ASSISTANT`, clipped at 4,000 chars, background-process
  notices skipped. But `_store` sends only `{content, namespace,
  importance}` — the session id is thrown away ("daar is nog geen veld
  voor"). There is: see the contract below. Phase 0 fixes Hermes first
  because it proves the contract on a path that already runs.
- **Installer pattern.** `cortexiq connect` already merges MCP config into
  Claude Code / Cursor / opencode settings idempotently (`connect.go`).
  Hook installation should follow the same shape.

## Core decision: sweep the transcript, do not POST per turn

The hook never sends messages itself. It triggers a **sweep** that reads
new lines from the transcript file (`transcript_path` is in every Claude
Code hook's stdin) and writes episodes. Three reasons:

1. The transcript is append-only and survives a server outage. A missed
   sweep is repaired by the next one; no local queue to lose or corrupt.
2. user/assistant pairing is natural in the file. Pairing a
   UserPromptSubmit hook with a Stop hook means carrying state between
   two processes for no benefit.
3. Idempotency lives in the file (message uuids), not in hook state.

The sweep keeps its offset in `~/.cortexiq-hook/state/<session>.json` and
advances it only after a server acknowledgement (`Unchanged` counts as
acknowledged). The hook itself starts the sweep detached under a lockfile
and exits immediately; a turn never waits on the server.

## Data contract (every capture path)

| Field | Value |
| --- | --- |
| `external_key` | `<agent>:<session_id>:<message uuid or content hash>` |
| `external_refs` | `session:<id>`, `repo:<owner/name or folder>`, `agent:<agent>` |
| `tags` | `["capture", "<agent>"]` — captures stay filterable and excludable |
| `importance` | low (0.3 proposed): explicit `remember` writes outrank auto-capture |
| `content` | one episode per turn, `user: …\n\nassistant: …`, clipped at 4,000 chars (Hermes shape) |

## Namespace: explicit config wins, else derive, never default

1. `CORTEXIQ_CAPTURE_NAMESPACE` (env or config file) — always wins.
2. Else derive from the git root of `cwd`: `/capture/<agent>/<repo>`.
3. Never silently write to `/`. Per-project namespaces bound the blast
   radius: capture can be switched off for one project without touching
   the rest, and a noisy namespace is visible in the dashboard as itself.

Hermes already does the per-profile version of this (`_ensure_namespace`
on first write); hooks reuse the idea, not the code.

## Per hook (Claude Code shape; Codex differs in events and files)

- **Stop** — thin trigger only: start the catch-up sweep detached. The
  sweep skips `tool_use`/`tool_result` blocks, sidechain (subagent)
  entries, `isMeta` injections and slash-command expansions. Tool output
  is never stored — unlike memhole, which stores it out of search,
  CortexIQ has no out-of-search tier, so storing it would only feed it
  to consolidation.
- **SessionStart** — two separate jobs. (a) Catch-up sweep: resumed or
  restarted sessions pick up whatever Stop missed. (b) Timeline
  injection, **only** for `source: startup` and `source: compact`:
  - `startup`: recent facts first, then episodes, under a hard char
    budget (~2,000). Nothing relevant, nothing injected — an empty
    "Uit mijn geheugen:" header every session is token waste.
  - `compact`: re-offer the top hits of the memory searches the summary
    just replaced (memhole's restore trick). The hook cannot know the
    summary, so the evidence is rebuilt from the transcript sweep plus
    the searches `recall` returned this session — which is why capture
    state should remember recent recall hits rather than only offsets.
  - `resume`: inject nothing; the context is already there.
- **PreCompact** — catch-up sweep only. The restore belongs to the
  SessionStart(`compact`) that follows; injecting in both places is
  worse than in neither.

## Invariants

- **Fail open.** A hook must never break or stall a session: always exit
  0, short timeout, errors go to a local log (warn once, then silent —
  the pattern `_store` in the Hermes plugin already uses). Exit 2 in
  Claude Code means "block the action"; memory capture never blocks.
- **No tool output, no subagent traffic, no injected harness text.**
  What the harness injects is not what the user said.
- **Secrets never reach the server unredacted** beyond what the write
  filter already guarantees. Capture inherits the operator's
  `CORTEXIQ_WRITE_FILTER` setting; it does not add its own redactor.
- **Capture is excludable per project** (namespace switch, above) and
  per episode (tags + purge work unchanged).

## Noise is the risk, not the mechanism

The precedent is Hermes: background-process notices landed as user
episodes and fed consolidation until `sync_turn` learned to skip them.
Layered defence: hook skips machine text → write filter refuses secrets
and terminal dumps → social filter drops closers. After two weeks of
Claude Code capture, measure before keeping it: episodes/day per
namespace, and what share of new facts cite capture episodes. If the
share is noise, the fix is a stricter skip list, not more volume.

## Phases

0. **Hermes `_store` to the contract.** Send `external_key`
   (`hermes:<session>:<hash>`), `external_refs` (`session:<id>`,
   `agent:hermes`), `tags: ["capture", "hermes"]`. Small, server-ready,
   proves idempotency on a running path.
1. **Claude Code.** One standalone script in `integrations/claude-code/`
   (no plugin-marketplace machinery). `cortexiq hook install claude-code`
   merges Stop/SessionStart/PreCompact into `settings.json`
   idempotently, next to what `connect` already does for MCP.
2. **Codex.** Separate hook events and rollout readers; document the
   `/hooks` trust step explicitly — untrusted hooks are skipped, and
   memhole hit exactly this. Only after Claude Code capture proves out.
3. **Server work only if refs fall short.** `zoom` neighbours can go
   exact via `external_refs: session:<id>` instead of "same namespace
   by time" (`ZoomBasis`). A `session_key` column is the follow-up only
   if that reads as noise in practice — measure, then migrate.

## Open question

Assistant text in or out by default? Hermes only captures it behind
`CORTEXIQ_CAPTURE_ASSISTANT=true` and argues "in" (a question without its
answer is half a memory). For coding agents most assistant text is
tool narration, already filtered by block type. Proposal: user always,
assistant text blocks only, clipped — but it is a product choice, not a
technical one, and phase 1 should ship with it as a config flag, default
off, flipping only on the phase-1 measurement.
