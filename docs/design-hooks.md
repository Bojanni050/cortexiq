# Design: transcript capture via client hooks

> Status: proposal — not implemented. Written 2026-12-12 and revised the same
> day after checking each claim against the code. Following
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
  closers. Since 2026-12-12 the code default is `CORTEXIQ_WRITE_FILTER=warn`
  with `CORTEXIQ_WRITE_FILTER_REDACT_SECRETS=true` (it was `off`; prod already
  ran `warn` through its `.env`). It is a pattern filter: it blanks what it
  recognises and nothing else, and an operator can still set `off`. Capture
  therefore treats the filter as a precondition to verify, not a guarantee to
  assume (see Invariants).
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

**Replay is a no-op only for identical content.** The same key with
different content returns `ErrExternalKeyExists` unless `Supersedes` is set
(`episode.go`). A transcript that was rewound, rewritten, or a turn that grew
after the first sweep hits exactly that. Rule: key on the message uuid, send
`Supersedes: true`, so a changed turn replaces its episode instead of failing;
when no uuid exists, key on the content hash, where a changed turn is simply a
new episode. Either way `ErrExternalKeyExists` counts as acknowledged: the
offset must never stall on one turn.

## Namespace: explicit config wins, else derive, never default

1. `CORTEXIQ_CAPTURE_NAMESPACE` (env or config file) — always wins.
2. Else derive from the git root of `cwd`: `/capture/<agent>/<repo>`.
   A namespace segment must match `^[a-z0-9][a-z0-9_-]{0,63}$`
   (`brain.go`), so the repo name is slugified first: lowercase, every other
   character becomes `-`, trimmed to 64, and two repos that collapse to the
   same slug get a short hash of the path appended. The namespace must exist
   before the first write (`create_namespace`, with a description), and the
   token the hook uses needs write access; a read-only token turns capture
   off with one logged warning.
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
- **Secrets never reach the server unredacted.** Two layers, because the
  server filter is a precondition and not a guarantee. (1) The sweep blanks
  what it can recognise (a short list: private-key blocks, `Bearer`/token
  shapes, `KEY=`/`PASSWORD=` assignments) before sending; this is also what
  the global rule "ruwe sessieturns alleen met secrets geblankt vóór opslag"
  asks for. (2) The server write filter (`warn` + redact, the default) catches
  the rest. Before the first capture the sweep checks that the server runs the
  filter and refuses to start when it reports `off`. That needs one small
  server change: expose the filter mode (for example in the MCP/HTTP
  `version`/status response); today it appears nowhere a client can read it.
  A pattern filter misses what it does not know; say so in the user docs.
- **Capture is excludable per project** (namespace switch, above) and
  per episode (tags + purge work unchanged).
- **The transcript format is not a contract.** `uuid`, `isMeta`, sidechain
  and block types are Claude Code internals that can change between
  releases. The parser ignores unknown fields, skips a line it cannot read
  instead of failing the sweep, and is covered by a test against a real
  recorded transcript kept as a fixture. A format change must show up as a
  failing test and a logged "N lines skipped", never as silent empty capture.

## Noise is the risk, not the mechanism

The precedent is Hermes: background-process notices landed as user
episodes and fed consolidation until `sync_turn` learned to skip them.
Layered defence: hook skips machine text → write filter refuses secrets
and terminal dumps → social filter drops closers. After two weeks of
Claude Code capture, measure before keeping it: episodes/day per
namespace, and what share of new facts cite capture episodes. If the
share is noise, the fix is a stricter skip list, not more volume.

Not yet checked: whether capture episodes go through consolidation like any
other episode. If they do, every turn costs LLM calls and feeds facts. Before
phase 1, decide (and verify in `consolidate`) whether the `capture` tag is
excluded from consolidation at first, so the two-week measurement runs on
raw episodes only and facts from capture are switched on deliberately.

## Phases

0. **Hermes `_store` to the contract.** *Built 2026-12-12 (not yet deployed to
   the installed plugin copies).* Sends `external_key`
   (`hermes:<session>:<hash>`), `external_refs` (`session:<id>`,
   `agent:hermes`), `tags: ["capture", "hermes"]`. The server side needed
   nothing; `internal/brain/hermes_capture_contract_test.go` pins replay,
   lookup by ref and the changed-content refusal. Left as it was: importance
   stays at the plugin's `0.5` default (the table's 0.3 is for the new hooks),
   and the key has no `Supersedes`, because the hash makes a changed turn a
   new key rather than a conflict.
1. **Claude Code.** The sweep is a Go subcommand, `cortexiq hook sweep`, in
   the binary users already have for `connect`: no Python or node runtime
   (this machine has no working Python, only node), and it shares the
   `external_key` normalisation with the server code. No plugin-marketplace
   machinery. `cortexiq hook install claude-code` merges
   Stop/SessionStart/PreCompact into `settings.json` idempotently, next to
   what `connect` already does for MCP. Fallback if Go is a problem: a node
   script, like the existing `require-remember.js`.
2. **Codex.** Separate hook events and rollout readers; document the
   `/hooks` trust step explicitly — untrusted hooks are skipped, and
   memhole hit exactly this. Only after Claude Code capture proves out.
3. **Server work only if refs fall short.** `zoom` neighbours can go
   exact via `external_refs: session:<id>` instead of "same namespace
   by time" (`ZoomBasis`). A `session_key` column is the follow-up only
   if that reads as noise in practice — measure, then migrate.

## Decision: assistant text is captured by default (2026-12-12)

Hermes captures assistant text only behind `CORTEXIQ_CAPTURE_ASSISTANT=true`.
For Claude Code and Codex it is **on by default**: user turns always, plus the
assistant's text blocks, clipped at 4,000 chars. Tool calls, tool results and
sidechains stay out (see Invariants), which removes most tool narration.

Why: the owner's global memory rule allows exactly "user and assistant turns,
no tool output", and the decisions ("we chose X because Y") live in assistant
text; a user-only episode keeps the question and loses the answer.

It stays a config flag (`CORTEXIQ_CAPTURE_ASSISTANT`, default `true` for these
clients) so it can be switched off per machine. The phase-1 measurement can
reverse the default: if assistant text shows up as noise (episodes per day,
share of new facts citing capture episodes), the fallback is user-only, not
more filtering.

## Cline (checked 2026-12-12, code phase 0+ built; the plugin probe is not)

Cline moved from shell-script hooks (`~/Documents/Cline/Hooks/TaskStart`
in the VS Code extension) to SDK plugins: `beforeRun`, `afterRun`,
`beforeModel`, `afterModel`, `beforeTool`, `afterTool`, `onEvent`, loaded
via `pluginPaths` or the hub. The old script hooks no longer appear in the
current docs, so do not build on them. Three layers, in order of certainty:

1. **MCP — built.** `cortexiq connect --app cline` (and `disconnect`)
   exist. `AppCline` in `internal/clients` writes
   `~/.cline/data/settings/cline_mcp_settings.json` (CLI) with
   `type: streamableHttp`, or drives `cline mcp add/remove` where the CLI is
   installed — the CLI knows which settings file the running Cline reads;
   the IDE extension keeps its own under globalStorage, which the file path
   cannot reach. `CLINE_MCP_SETTINGS_PATH` overrides the file path.
   `autoApprove`/`alwaysAllow` are written empty, so tools are never
   silently auto-approved. Cline's env-expansion syntax in headers is
   unverified: `HeaderValue` falls back to the Claude `${NAME}` form and a
   test pins that fallback as a fallback, not as support.
2. **Rules — not built, is a paste-in.** `.cline/rules/cortexiq.md` (project)
   or the global rules directory, directing Cline to `recall` before
   answering about past work and to `remember` finished decisions. Rules are
   soft: the model may ignore them. Deterministic injection depends on what
   `beforeModel` is allowed to modify; unspecified in the docs, answered by
   the probe below.
3. **Capture — the sweep survives, the cursor changes.** `afterRun` spawns
   the sweep detached (the plugin's own try/catch is the fail-open layer,
   and what a failed hook does to a run must be tested, not assumed).
   Cline's transcript is a fully rewritten JSON document at
   `~/.cline/data/sessions/<sessionId>/<sessionId>.messages.json`, not an
   append-only log: the cursor is therefore the last processed message id,
   not a byte offset. Only `type: "text"` blocks; strip the
   `<user_input mode="…">` wrapper; lead agent only (`parent_agent_id`
   null), subagents skipped. `external_key` is
   `cline:<sessionId>:<message.id>`; the namespace derives from
   `workspaceInfo` in the hook context (`rootPath`, `associatedRemoteUrls`)
   exactly as for the other clients. `~/.cline/data/logs/hooks.jsonl` is an
   observability log full of tool payloads — never a transcript source.

**First step is a probe, not the plugin**: a minimal file-based plugin
logging `beforeRun`/`afterRun` to answer (a) whether this Cline version
loads file-based plugins without the hub, (b) what exactly is in the hook
context, (c) what a throwing hook does to the run. Until then, capture for
Cline stays phase 2 alongside Codex, after Claude Code capture proves out.
