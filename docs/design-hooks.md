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
1. **Claude Code.** *Built 2026-12-12 as a port of the node trial, see "Phase 1
   as built" below; not yet switched on in a real `settings.json`.* The sweep is a Go subcommand, `cortexiq hook sweep`, in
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

## Phase 1 as built (2026-12-12): the node trial, ported

From 2026-12-07 a node Stop hook (`~/.claude/hooks/cortexiq-archive.js`) ran
as a trial and stored ~170 episodes. `cortexiq hook` is its Go port, and it
keeps the trial's shape on purpose: the same episodes come out byte for byte
(checked on three real transcripts, 99 episodes, redaction included), so the
trial's data is replaced in place, not duplicated.

- **Entry:** `cortexiq hook run` reads the hook JSON on stdin, starts
  `cortexiq hook sweep` detached and returns 0 within milliseconds. Sub-agent
  runs (`agent_id`) and malformed input are ignored. It skips the server
  bootstrap (`skipBootstrap`): a hook runs on a laptop with no database.
- **Sweep:** parse the transcript, build episodes, send those whose
  `sha1(content)` differs from `state/<session>.json`. The first refusal stops
  the pass; state only advances for acknowledged episodes. A missing namespace
  is created once and the write retried.
- **What is a turn:** one human prompt (not tool results, `isMeta`, sidechains,
  compaction summaries, command expansions, hook feedback, `origin` other than
  human) plus the text blocks of every assistant record after it. One episode
  per turn, so a growing answer re-sends the same key (`supersedes`), which is
  why this is a sweep and not a per-turn POST.
- **Shape:** namespace `/archief/claude-code/<project>` (last folder of cwd,
  slugified), key `cc:<session>:<user-uuid>:<part>`, refs `session:<id>`, tags
  `sessie,claude-code`, importance 0.3. Content is
  `Gebruiker: …\n\nAssistent: …`, redacted, cut at 8,800 bytes on a line break
  (`(deel i/n)`), because the server refuses more than 10,000.
- **Redaction:** keys, tokens, private keys, passwords, long random runs,
  e-mail and Dutch phone numbers are blanked **before sending**, independent of
  the server's write filter. RE2 has no lookaround; the three lookaround rules
  of the node version are checked in code (`internal/capture/redact.go`).
- **Scope:** `config.json` (`enabled`, `since`, `allow`, `exclude`,
  `skipTerms`, optional `apiUrl`) in `~/.claude/cortexiq-archive/`
  (`CORTEXIQ_ARCHIVE_HOME` overrides). No `allow` entry means nothing is
  captured. URL and token: `CORTEXIQ_API_URL`/`CORTEXIQ_API_TOKEN`, else
  `apiUrl`, else a Hermes `.env`. The token is never written by this code.
- **Install:** `cortexiq hook install claude-code [--allow <dir>] [--dry-run]
  [--settings <file>]` adds the command to Stop, PreCompact and SessionStart,
  replaces the `cortexiq-archive.js` entry in place, keeps key order and every
  other hook, writes `settings.json.bak-cortexiq-hook-<time>`, and is a no-op the
  second time. `uninstall` removes only its own entries.
- **Added later the same day (2026-12-12):**
  - *Filter check.* `/api/v1/status` now carries `write_filter: {mode, redact_secrets}`.
    Before sending, the sweep asks once per pass and only when something is to
    be sent; mode `off` stops it (`fout=write filter van de server staat op off`).
    A server that does not report a mode (older build) or cannot be asked does
    **not** stop it: a missing field must not silence a working archive until
    the server is upgraded.
  - *Assistant switch.* `CORTEXIQ_CAPTURE_ASSISTANT` (env, beats) or
    `captureAssistant` in config.json, default on. Off stores the user's text
    only, under the same keys; a turn still needs an answer to count as finished.
    The assistant text is clipped at 4,000 characters, head kept, cut marked
    `[…ingekort]`. Skip terms look at the whole turn, not at what survives the
    clip or the switch. A session swept again after this change re-sends its
    long answers clipped (same key, `supersedes`).
  - *SessionStart injection (phase 1b), reduced.* `hook run` on SessionStart
    with `source` startup or compact asks the server for the project's newest
    facts (`/projects/<project>`, up to 8) and the questions of its latest archived
    turns (`/archief/claude-code/<project>`, up to 5, this session excluded),
    and prints them as `additionalContext` under a 2,000-character budget,
    labelled as stored notes, not instructions. Compact adds the last four
    archived turns of this session. Nothing found, or any error, or no answer
    within 4 s: it prints nothing. Resume, clear and fork inject nothing.
    Only for allowed projects; `CORTEXIQ_INJECT_CONTEXT` or `injectContext`
    switches it off. **Not as designed:** the compact restore does not re-offer the
    session's recall hits (capture keeps no recall state yet), so it rebuilds from
    the archive instead; relevance is "recent", not a query.
  - *One sweep per session.* `state/<session>.lock`, created exclusively (stdlib only, same on Windows), is held for the whole pass and the transcript is read after it is taken. A second sweep of the same session waits up to two minutes rather than skipping: the holder may have read the transcript before the newest turn was written, and the last turn of a session has no later hook. A lock older than six minutes belongs to a dead sweep and is taken over; a sweep that never gets it logs `fout=lock:` and leaves the other's lock alone. Added after two overlapping sweeps raced on one `external_key` and the loser got a 409.
- **Not built:** Codex (phase 2, waits for the Claude Code measurement); recall-hit
  state for a closer compact restore.
- **Unreadable lines** are counted and logged (`regels-overgeslagen=N`): the
  transcript format is the client's, not a contract, and a parser that finds
  nothing must show up as skipped lines, not as an empty archive.

## Measurement (set up 2026-12-12)

`scripts/measure-capture.sh` is the review the design asks for after two weeks
of capture. It only reads: the server session is read-only
(`default_transaction_read_only`) and every statement is a SELECT. Run it from a
machine with `ssh strato-vps`. The review is due **2026-12-21**, two weeks after
the node trial started (the trial's data is the same archive, see "Phase 1 as
built").

What it reports, and what it settles:

1. Episodes per day per project, and per active day. This is the volume the
   design says to watch.
2. Size: median, p90 and maximum characters, how many answers were clipped
   (`[…ingekort]`), how many turns were split in parts, how many have no answer.
3. Whether the archive reaches consolidation. **Answered on 2026-12-12: it does
   not.** `/archief` carries `consolidation.enabled=false`, an override the
   namespace config merges into every descendant, and `consolidateByID` returns
   before doing any work for a disabled namespace. No fact cites an archive
   episode. So the open question under "Noise is the risk" has an answer: the
   two-week measurement already runs on raw episodes only, and facts from capture
   are off until someone turns that switch on deliberately. It also means the
   "share of new facts that cite capture" is 0 by construction until then; the
   script keeps printing it so a change shows up.
4. Hygiene: groups of identical episodes in one namespace (should be 0).

Baseline, 2026-12-12 (197 live episodes, 7 days since 2026-12-07):

| | |
|---|---|
| `/archief/claude-code/cortexiq` | 157 episodes on 5 active days, 31.4 a day |
| `/archief/claude-code/castborg` | 40 episodes on 2 active days, 20.0 a day |
| Size | median 1,056 characters, p90 2,635, maximum 7,282; 2 clipped, 0 split, 0 without answer |
| Consolidation | switch `false`, 0 facts citing the archive, 0 runs with LLM calls on it, of 663 new facts |
| Duplicates | 0 groups |

What this does **not** measure, and the review has to judge by hand: whether
archive episodes show up in `recall` over `/` and push out better hits (there
is no recall log to count from; try a handful of real queries and look at where
the archive ranks), and whether assistant text is worth its tokens. The design
sets no numeric threshold; the fallback it names is user-only capture
(`CORTEXIQ_CAPTURE_ASSISTANT=false`) and a stricter skip list, not more
filtering.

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

## Decision held: Cline capture waits for the 2026-12-21 review

The build shape is chosen — full reuse of the existing sweep — but no Cline
capture code is to be written until the phase-1 measurement review on
2026-12-21 has judged the volume and the default assistant-text capture.
The rationale: one sweep implementation owns the session lock, filter
check, BOM tolerance, state advancement, namespace creation and tests. A
parallel Cline sweep would duplicate all of that and let the variants
drift, including the 409 race the lock just fixed. The held shape is:

- Generalise `internal/capture` only at the client edges: transcript
  parsing and episode construction become client-parametrised; config,
  state, locking, redaction, the server client and the posting loop stay
  shared.
- Claude Code remains the reference client: behaviour, keys
  (`cc:<session>:<uuid>:<part>`), namespace (`/archief/claude-code/<slug>`),
  tags and state files do not change.
- Cline follows the proven probe mapping: a minimal SDK plugin in
  `integrations/cline/` where `afterRun` spawns the same
  `cortexiq hook sweep` detached; the sweep scans the newest
  `~/.cline/data/sessions/<id>/` directories with `ended_at` set, uses the
  last processed message id as its cursor, keeps only `text` blocks from
  the lead agent, and keys episodes `cline:<sessionId>:<message.id>:<part>`
  under `/archief/cline/<slug>` with tags `sessie,cline`.
- `cortexiq hook install cline` installs that plugin idempotently; without
  it the build is incomplete, because installation is part of the proven
  Claude Code shape.

Until the review passes, the Cline section below stays a proven mapping,
not a build order.

## Cline (checked 2026-12-12; MCP built, plugin probe done the same day)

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
   soft: the model may ignore them. Deterministic injection via
   `beforeModel` (`appendContext`) is possible per the docs table but was not
   exercised by the probe; it stays the open question for the timeline
   injection, to be answered when capture is built.
3. **Capture — the sweep survives, the cursor changes.** `afterRun` spawns
   the sweep detached. The probe proved the fail-open layer holds on its
   own: a throwing hook produced a status notice and the run still
   completed; the plugin's own try/catch remains as the first line, the
   host's `ignore` mode (3s timeout, degraded after repeated failures) as
   the second. Cline's transcript is a fully rewritten JSON document at
   `~/.cline/data/sessions/<sessionId>/<sessionId>.messages.json`, not an
   append-only log: the cursor is therefore the last processed message id,
   not a byte offset. Only `type: "text"` blocks; strip the
   `<user_input mode="…">` wrapper; lead agent only (`parentAgentId` null in
   the snapshot), subagents skipped. `external_key` is
   `cline:<sessionId>:<message.id>`.

**Probe results (2026-12-12, CLI 3.0.76 / core 0.2.2, local path install):**

- (a) **Loads without hub involvement.** `cline plugin install <local path>`
  copies into `~/.cline/plugins/_installed/local/<name>-<hash>/` and the
  plugin fired on the next CLI session. The hub was not required for
  loading; `cline hub plugins` only reports on a hub that happens to be up.
- (b) **Context is `snapshot` only**: `agentId`, `agentRole`,
  `parentAgentId`, `conversationId`, `runId`, `status`, `iteration`,
  `messages`, `pendingToolCalls`, `usage`, `lastError`, `lastErrorClass`.
  `afterRun` adds `result` (`outputText`, `messages`, `usage`, `error`, …).
  No cwd, no workspace, no transcript path — the two id spaces do not meet:
  `conversationId` (`conv_…`) and `agentId` appear nowhere in the session
  files on disk, and the session directory is keyed by an unrelated
  `<epoch>_<rand>` `<sessionId>`. The sweep therefore cannot be pointed at
  "the current session" from the hook. It must instead, on each `afterRun`,
  scan the newest session directories under `~/.cline/data/sessions/` and
  sweep those whose `<id>.json` `ended_at` is set — namespace derivation
  likewise comes from that file's `cwd`/`workspace_root` (plus its git
  remote), not from the hook. CLI sessions land at
  `data/sessions/<id>/` with `source: "cli"`; Desktop sessions keep the
  `session_<id>/` layout. `beforeModel` carries host-only objects in its
  payload (the sandbox drops non-serializable values with a warning), so
  the probe logs only `beforeRun`/`afterRun`; they are clean.
- (c) **Fail-open confirmed on this version.** An `afterRun` that always
  threw produced one status notice (`Plugin "<name>" hook:afterRun failed:
  …The plugin is still active; repeated failures will turn it off.`) and
  the run ended `completed` with exit 0.

Capture for Cline stays phase 2 alongside Codex, after Claude Code capture
proves out — now with the mapping proven instead of assumed. The probe
(`%USERPROFILE%\cline-probe`, installed under its own name) is left in place
for the next run; the throwing variant was removed.

## OpenCode (built 2026-12-19; V2 plugin API, installed global)

OpenCode loads plugins, not stdin hooks: a V2 plugin is a plain
`{ id, setup }` object (no imports needed) discovered in
`.opencode/plugins/<name>/` (project) or `~/.config/opencode/plugins/<name>/`
(global, loaded by the CLI and by OpenChamber Desktop alike). The installed
OpenCode is v2.4.3, which rejects the V1 function-export shape, so only the
V2 form is generated.

The plugin is the thin client edge; everything else is shared with the other
clients in Go:

- **Trigger.** `ctx.event.subscribe` watches `session.execution.succeeded/
  failed/interrupted`, `session.idle` and `session.status` (idle-like values
  only). Several families are accepted because they differ between releases;
  duplicates are harmless (below).
- **Turn reading.** `ctx.session.context({ sessionID })`, read
  defensively: `{info, parts}` wrappers and flat messages both accepted,
  text parts only, last user message plus the assistant texts after it.
  Tool parts, reasoning and subagent traffic never leave the plugin.
- **Dedupe and ordering.** Per session the plugin remembers
  `{ userID, sig }` (sig = prompt+answer length): an unchanged turn is not
  re-sent, a grown answer is re-sent under the same external key
  (`supersedes`). Sends are serialised per session through a promise chain
  that resolves on child exit (15 s cap), so a shorter earlier version can
  never overwrite a complete one — a race the first end-to-end test exposed.
- **Handoff.** The turn goes as JSON on stdin to
  `cortexiq hook run --client opencode`, spawned detached; the Go side does
  config, allow list, skip terms, redaction and posting, fail-open, exactly
  like the Vibe per-turn path. No pending-turn store is needed: the plugin
  only sends complete turns.
- **Shape.** Namespace `/archief/opencode/<project>` (inherits the
  `/archief` consolidation-off override), key
  `opencode:<session>:<messageID>:<part>`, refs `session:<id>` and
  `message:<id>`, tags `sessie,opencode`, importance 0.3. Unlike
  `BuildVibeEpisodes`, `BuildOpenCodeEpisodes` honours
  `CORTEXIQ_CAPTURE_ASSISTANT`/`captureAssistant`.
- **Install.** `cortexiq hook install opencode [--global] [--allow …]
  [--allow-all] [--dry-run]` writes `index.js` + `package.json` (marker:
  "CortexIQ capture plugin"; install refuses to clobber a foreign plugin,
  uninstall removes only marked files). The embedded exe path is the binary
  the install ran from, so a `go build` upgrade takes effect without
  reinstalling.
- **Not yet verified in a real session.** The exact V2 event payloads
  (`data` vs `properties`, `location.directory`) and the
  `session.context` message shape are read defensively across variants; the
  first real turn must show up as `opgeslagen key=opencode:…` in
  `~/.claude/cortexiq-archive/log.txt`. If a shape is missed, the fix belongs
  in the plugin's readers, not in the Go side.
