# CortexIQ Go Backend Code Review Report

**Date:** 2026-12-22
**Scope:** `cmd/cli/` and `internal/` (security, multi-tenancy, authentication/OAuth, concurrency, DB/SQL safety, and reliability)
**Method:** Five parallel static audits covering the entire Go backend, plus direct spot-verification of top Critical/High findings.

> **Environment note:** `go vet ./...` could not run inside the sandbox because the Go build/module cache (`C:\Users\bojan\AppData\Local\go-build` and `C:\Users\bojan\go`) was inaccessible from the sandbox. No application files were modified during the initial review.

## Fix Batches

- [x] **Batch 1 (AuthZ & Isolation):** C1, C2, H8, H11, H14
- [x] **Batch 2 (Safety & Data Loss):** C4, H7, H10, H15, H16
- [x] **Batch 3 (SSRF, Network & Secrets):** C5, H6, H12, H13, H20
- [x] **Batch 4 (Reliability & Crashes):** H17, H18, H19, worker/scheduler/dedup fixes

---

## Verified Clean Areas

- **SQL injection:** All queries in `internal/queries/*.sql.tmpl` and `internal/brain/*.go` parameterize user input via `sqltmpl` `.Bind` or `$N`. Dynamic table/column names come from hardcoded literal sets.
- **Template XSS:** `internal/webui/{login,account,admin,spaces}.go` and `internal/oauth/templates.go` use `html/template` with auto-escaping.
- **Static path traversal & open redirects:** `brand.go` and `graph.go` use `path.Base` + extension checks + `embed.FS`. Dashboard redirects stay same-origin.
- **Crypto & secret storage:** `auth.Set.authenticate` uses constant-time SHA-256 comparison without early exit. `llmreg/crypto.go` uses AES-256-GCM with fresh 12-byte random nonces. OAuth enforces PKCE `S256` only, atomic `ConsumeCode`, and transactional refresh rotation with reuse detection.
- **DB transaction hygiene:** All `Begin(ctx)` calls have `defer tx.Rollback(ctx)`, and no DB transaction is held across external LLM/HTTP calls.

---

## Critical

### C1. Cross-namespace fact exfiltration & provenance poisoning via hypotheses
- **Locations:**
  - `internal/brain/hypothesis.go:98-134` (`verifiedFactIDs`)
  - `internal/brain/hypothesis.go:278-345` (`attachSourceFacts`)
  - `internal/brain/hypothesis.go:498-517` (`ConfirmHypothesis`)
  - `internal/brain/counter_hypothesis.go:67-75` (`proposeCounterHypothesis`)
- **Issue:** `verifiedFactIDs` checks `SELECT id FROM facts WHERE id = ANY($1)` without `namespace_id` or `deleted_at IS NULL`. A caller scoped to `/tenant-a` can reference `/tenant-b`'s fact IDs, read their contents via `attachSourceFacts`, send them to the critic LLM via `proposeCounterHypothesis`, and link `/tenant-b`'s `episode_id`s onto `/tenant-a`'s confirmed fact.
- **Fix:** Pass `nsID` into `verifiedFactIDs` and filter `namespace_id = $2 AND deleted_at IS NULL`. Filter `attachSourceFacts`, `ConfirmHypothesis`, and `proposeCounterHypothesis` by the hypothesis's `namespace_id` (and reject/exclude foreign or deleted facts).

### C2. Systemic read-only bypass across MCP, WebUI, and `internal/brain`
- **Locations:**
  - `cmd/cli/mcp.go:258-295` (`readOnlyMCP`)
  - `internal/webui/memory.go:193-204` (`factItem` `confidence`)
  - `internal/webui/reasoning.go:81-98` (`goalItem` `complete`, `abandon`, `update`)
  - `internal/webui/reasoning.go:237-276` (`hypothesisItem` `confirm`, `reject`, `revive`, `reopen`, `refine`, `status`)
  - `internal/webui/reasoning.go:312-323` (`contradictionItem` `resolve`)
  - `internal/brain/*.go` (missing `requireWrite(ctx)` in ~30 mutating methods)
- **Issue:**
  1. `readOnlyMCP` ignores `json.Unmarshal` errors and truncates bodies >1 MiB, failing open on malformed JSON, JSON-RPC batch arrays, and oversized payloads.
  2. WebUI mutating action routes above do not check `r.Method`, allowing `GET` requests that bypass both `readOnlyWeb` and `http.CrossOriginProtection` (and enabling top-level `GET` CSRF with `SameSite=Lax` cookies). `reasoning.go:61-63,217-219` also discard `readBody` errors.
  3. Mutating `Brain` methods missing `requireWrite(ctx)`: `ForgetEpisode`, `PurgeEpisodeByQuery`, `RetractEpisode`, `RetractEpisodeByID`, `RetractFact`, `PurgeEpisode`, `PurgeFact`, `PurgeNamespace`, `UpdateFactConfidence`, `CreateGoal`, `CompleteGoal`/`CompleteGoalWithEvidence`, `AbandonGoal`, `UpdateGoal`, `DeleteGoal`, `CreateHypothesis`, `UpdateHypothesisStatus`, `ConfirmHypothesis`, `ReopenHypothesis`, `RejectHypothesis`, `RefineHypothesis`, `ReviveHypothesis`, `CreateFailure`, `DeleteFailure`, `CreateCausalLink`, `DeleteCausalLink`, `ResolveContradiction`, `UnresolveContradiction`, `SetContext`, `ClearContext`, `CreateMentalModel`, `CreateMentalModelQueued`, `RefreshMentalModel`, `UpdateMentalModel`, `DeleteMentalModel`, `UpdateMentalModelTags`, `ClearMentalModel`, `DedupeFacts` (when `opts.Apply == true`), `SweepCleanup`, `EnqueueWrite`, `SetScheduleConfig`.
- **Fix:** Fail closed in `readOnlyMCP` (reject >1 MiB with 413, invalid JSON/arrays with 400/403) and add a transport-agnostic `ToolHandlerMiddleware` in `newMCPServer`. Enforce `POST`/`PUT` on the WebUI action branches and handle `readBody` errors. Add `requireWrite(ctx)` to all mutating `internal/brain` methods.

### C3. Default `0.0.0.0` bind with optional auth and no `Origin`/`Host` validation on MCP
- **Locations:** `cmd/cli/main.go:56-59,74,1094`, `cmd/cli/mcp.go:335-373`
- **Issue:** Unconfigured `mcp serve` / `serve` / `http serve` listens unauthenticated on `0.0.0.0` without DNS-rebinding `Origin`/`Host` validation.
- **Fix:** Default `--host` to `127.0.0.1`, refuse non-loopback binds without auth unless explicitly opted in, and validate `Origin`/`Host` on MCP endpoints.

### C4. Destructive `DeleteNamespace` with no benchmark prefix guard
- **Locations:** `internal/benchmark/runner.go:71-73,290-302`
- **Issue:** `normalizeNamespace` accepts any non-root namespace (e.g. `/projects`), so `Keep: false` cascades and deletes real memories while discarding the error.
- **Fix:** Enforce `cfg.Namespace == "/benchmark"` or `strings.HasPrefix(cfg.Namespace, "/benchmark/")` before calling `DeleteNamespace`, and return/log the error.

### C5. Incomplete secret redaction in `noise.secretPatterns`
- **Locations:** `internal/noise/noise.go:39-51`
- **Issue:** Misses `sk-proj-...` / `sk-svcacct-...` OpenAI keys; redacts only the PEM header line (leaving private key body/footer); stops `secret_assignment` at whitespace inside quoted passwords; misses `rediss://`, `amqps://`, `http://`, `https://`, `ftp://` credentials.
- **Fix:** Broaden OpenAI key regex, match full multiline PEM blocks, support quoted values in `secret_assignment`, and add the missing URL schemes.

---

## High

### H6. SSRF, stored provider API key exfiltration, and missing HTTP timeout
- **Locations:** `internal/webui/models.go:66-86,113-133`, `internal/llmreg/store.go:123-160`, `internal/llmreg/models.go:77-143`
- **Issue:**
  - `UpsertProvider` does not validate `base_url` and keeps the existing `api_key` when `EXCLUDED.api_key = ''` even if `base_url` changes — enabling exfiltration of stored provider keys to an attacker host and SSRF to internal/metadata endpoints.
  - `modelsPath` checks `strings.Contains(base, "deepinfra.com")` instead of matching parsed hostname.
  - `webui/models.go` passes `http.DefaultClient` (no timeout, follows redirects).
- **Fix:** Validate `base_url` scheme/host/IP (with explicit opt-in for local providers), clear `api_key` when `base_url` origin changes without a new key, match DeepInfra by parsed hostname, and pass a timeout-bounded `*http.Client` refusing unsafe redirects.

### H7. Broken `ESCAPE ''` disables child-namespace guard in `PurgeNamespace`
- **Location:** `internal/brain/purge.go:257-265`
- **Issue:** `likePatternForDescendants` escapes `_` as `\_`, but `ESCAPE ''` disables escaping in PostgreSQL, allowing `PurgeNamespace` to delete a parent namespace that still has children.
- **Fix:** Change `ESCAPE ''` to `ESCAPE '\'`.

### H8. Fail-open empty `namespaceIDs` in `internal/queries`
- **Locations:** `internal/queries/queries.go:61-63,90-92,148-150,244-246,256-258,277-279`, `internal/queries/recall.sql.tmpl` (`{{if .Args.namespace_ids}}`)
- **Issue:** An empty slice omits `AND namespace_id IN (...)` entirely, widening a zero-namespace query to all namespaces.
- **Fix:** Require an explicit `allNamespaces` / `all` intent to omit the filter; otherwise emit `AND FALSE` (or return an error).

### H9. Cross-namespace link & state tampering in goals, causal links, and failures
- **Locations:** `internal/brain/goal.go:46-60,260-264,274-321`, `internal/brain/causal.go:26-41,87-107,126-155`, `internal/brain/failure.go:17-39`
- **Issue:** `CreateGoal` does not verify `parent.NamespaceID == nsID` or `deleted_at IS NULL` (completing a child auto-completes a foreign parent). `CreateCausalLink`, `DetectCausalLinks`, `TraceCausalChain`, and `CreateFailure` lack namespace verification on referenced IDs.
- **Fix:** Verify referenced parent/cause/effect/goal IDs belong to `nsID` (and aren't deleted), and pass `nsIDs` into `TraceCausalChain`.

### H10. Unbounded recursive CTE without cycle detection in `TraceCausalChain`
- **Locations:** `internal/webui/reasoning.go:441-450`, `internal/brain/causal.go:126-156`, `cmd/cli/mcp_tools_reasoning.go:121-123`
- **Issue:** Caller-controlled `depth` has no upper bound and the `UNION ALL` recursive CTE has no cycle detection or `LIMIT` (plus `direction="both"` falls through to forward-only).
- **Fix:** Clamp `maxDepth` (e.g., 1..25/50), track visited IDs in the CTE path array, and cap returned rows.

### H11. Authorization TOCTOU in `CreateToken`
- **Location:** `internal/account/selfservice.go:160-211`
- **Issue:** `admin` / `Owns()` is checked outside `pgx.BeginFunc`, and the `FOR UPDATE` query inside never re-checks `admin` or `disabled_at IS NULL`. Races with `SetAdmin(false)` and `DeleteSpace`.
- **Fix:** Move the `admin`/`account_memoryspaces` ownership check and `AND disabled_at IS NULL` inside the `FOR UPDATE` transaction.

### H12. `X-Forwarded-For` trust bypasses OAuth/login rate limits + IPv6 `[::1]` bug
- **Locations:** `internal/oauth/oauth.go:388-413`, `internal/webui/login.go:141-148,265-289`
- **Issue:** `oauth.clientIP` trusts the leftmost `X-Forwarded-For` entry (spoofable when proxies append), and stripping `:port` from `[::1]:12345` leaves `[::1]` != `"::1"`. `webui/login.go` trusts `X-Forwarded-For` from any loopback/private peer, enabling rate-limit bypass, unbounded map growth, and unbounded SMTP goroutines.
- **Fix:** Use `net.SplitHostPort` + `net.ParseIP`, trust only explicitly configured proxies, take the rightmost entry (or proxy-overwritten header), cap rate-limit maps, and bound SMTP sends with a worker pool/semaphore.

### H13. `/oauth/revoke` missing Basic Auth / ownership check & non-atomic family revocation
- **Locations:** `internal/oauth/token.go:216-244`, `internal/oauth/store.go:378-400`
- **Issue:** Omitting `client_id` skips client authentication; authenticated clients can revoke other clients' tokens; revoking a refresh token and its family runs as two statements outside a transaction.
- **Fix:** Share client auth (including Basic Auth), bind `AND client_id = $3` when authenticated, and execute both updates in one transaction.

### H14. Disabled CIMD clients stay active up to 1 hour via cache bypass
- **Location:** `internal/oauth/cimd.go:108-130`
- **Issue:** `cimdClient` returns cached entries on line 110 without checking the authoritative `disabled` flag in Postgres.
- **Fix:** Query `disabled` from `oauth_clients` even on cache hits (and avoid fetching/upserting metadata for already-disabled clients).

### H15. Non-atomic hypothesis & goal state transitions
- **Locations:** `internal/brain/hypothesis.go:402-589,700-800`, `internal/brain/consolidate_hypothesis.go:225-249`, `internal/brain/goal.go:226-398`
- **Issue:** Updates use `WHERE id = $1` without `AND status = $2 AND deleted_at IS NULL` (and `confirmed_fact_id IS NULL` in `ConfirmHypothesis`), and event inserts run outside the update transaction.
- **Fix:** Wrap update + event insert in a transaction with explicit state/not-deleted predicates and check `RowsAffected() == 0`.

### H16. `validateDimensionLock` overwrites `vector_dimension` on transient DB errors
- **Location:** `internal/db/db.go:258-271`
- **Issue:** Falls into `INSERT ... ON CONFLICT DO UPDATE` on *any* error from `SELECT`, not only `pgx.ErrNoRows`.
- **Fix:** Only insert when `errors.Is(err, pgx.ErrNoRows)` (with `ON CONFLICT DO NOTHING`); return all other errors.

### H17. `sync.WaitGroup` race in `embedder.Cached.Embed` & unchecked `resp.Data[0]` panic
- **Locations:** `internal/embedder/cache.go:48-60`, `internal/embedder/openai.go:78-82`
- **Issue:** `wg.Add(1)` runs *after* `inflight.LoadOrStore`, allowing waiters to return `(nil, nil)` or panic on `WaitGroup` reuse; leader panics leave waiters with `(nil, nil)`. `OpenAI.Embed` indexes `resp.Data[0]` without checking `len(resp.Data) == 0`, `len(embedding) == o.dims`, or `NaN`/`Inf`.
- **Fix:** Call `wg.Add(1)` before `LoadOrStore`, recover leader panics into `callInfo.err`, and validate embedding length and finiteness.

### H18. Missing `NaN`/`Inf`/negative cost guards & `observability.Restore` panic
- **Locations:** `internal/observability/metrics.go:264-266`, `internal/observability/pricing.go:85-94`, `internal/observability/persist.go:102-109,149`, `internal/llmreg/manual_price.go:53-63`, `internal/modelprice/prices.go:254-264`, `internal/llmreg/models.go:297-364`
- **Issue:** `NaN`/`+Inf` and mixed-sign negative rates slip through; negative costs panic `prometheus.Counter.Add`, `NaN` permanently poisons `metric_counters` via `GREATEST(x, NaN)`, and `Restore` uses `vec.With(...)` which panics on schema mismatch.
- **Fix:** Validate finiteness and non-negativity individually at every boundary, clamp token counts, and use `GetMetricWith` in `Restore`.

### H19. Empty-role panic in benchmark formatting & empty-namespace fail-open in scheduler
- **Locations:** `internal/benchmark/runner.go:187-190`, `internal/benchmark/dataset.go:81-91`, `internal/schedule/scheduler.go:263-284`
- **Issue:** `turn.Role[:1]` panics on empty `Role`. `if len(allowed) > 0 && !allowed[id]` runs every namespace when `s.Namespaces` returns an empty slice.
- **Fix:** Reject empty `turn.Role` and use rune-aware casing; in `Scheduler.runNamespaces`, skip filtering only when `s.Namespaces == nil`.

### H20. CLI & Capture security defects
- **Plaintext secrets in `cortexiq env`:** `cmd/cli/cli_env.go:31-41` misses `CORTEXIQ_API_TOKENS` (plural) and prints secrets ≤4 chars in full.
- **Shell injection in generated hook commands:** `cmd/cli/hook_install.go:37-39`, `cmd/cli/hook_vibe_install.go:19-20` wrap `exe` in double quotes without shell escaping.
- **Vibe allow/exclude bypass & unconditional payload dump:** `internal/capture/vibe_desktop.go:52-54,306-315` skips `Allowed(cwd, cfg)` for projectless/scratch sessions; `cmd/cli/hook_vibe.go:33` writes unredacted `vibe-last-payload.json` unconditionally.
- **Allowlist prefix bypass:** `internal/capture/episodes.go:36-51` lacks trailing `/` on `norm(root)`.
- **`SeedGitLog` bypasses redaction/filters:** `internal/capture/gitseed.go:148-166` skips `Redact()`, `SkipTerms`, `Since`, and `filterRefuses`.
- **Prompt boundary breakout:** `internal/capture/inject.go:180-220` does not strip standalone `</cortexiq-memory>` tags.
- **Tokens in argv/errors:** `internal/clients/clients.go:181-210`, `cmd/cli/connect.go:154-165`, `cmd/cli/token.go:82,110`.

---

## Medium

- **Tenant leak via `/api/v1/consolidation/live`:** Missing from `sharedPaths` (`cmd/cli/memoryspace.go:95`); `internal/webui/live.go:59-64` exposes global consolidator state and raw peer error text. Internal error strings are also returned in `internal/webui/status.go:94,124,129`, `internal/webui/models.go:243`, and `internal/llmreg/models.go:132`.
- **Stale closed-DB handler caches after memoryspace deletion:** `cmd/cli/memoryspace.go:60-90` (`byMemoryspace`) and `cmd/cli/mcp_memoryspace.go:27-28,105-114` never evict entries after `ForgetMemoryspace`.
- **OAuth hardening:** Unauthenticated CIMD fetch/DB-insert/cache DoS (`internal/oauth/cimd.go:75-129`); incomplete SSRF IP blocklist missing NAT64 `64:ff9b::/96` and RFC 6890 special-use ranges (`internal/oauth/cimd.go:282-297`); unbounded `limiter.buckets` (`internal/oauth/ratelimit.go:29-51`); `/oauth/token` skipping `redirect_uri` check when omitted (`internal/oauth/token.go:107-110`); unsalted SHA-256 session key derivation from `AdminPassword` (`internal/oauth/oauth.go:447-482`).
- **Account & DB races:** `AllowMemory` TOCTOU (`internal/account/limits.go:48-71`); missing `disabled_at IS NULL` in self-service mutations (`internal/account/selfservice.go:104,187,237,259`); `DeleteSpace` calling non-transactional `DROP DATABASE` inside an uncommitted tx on a separate pool conn (`internal/account/selfservice.go:289`, `internal/memoryspace/memoryspace.go:168-192`).
- **Worker & scheduler reliability:** `runWriteJob` finalizes with cancelled `ctx` and `RecoverStaleWrites` retries poison-pill jobs forever (`internal/brain/write_worker.go:146-170`, `internal/brain/write_jobs.go:235-246`); `Scheduler.Run` lacks panic recovery/nil guards and starves `ctx.Done()`/`changes` under continuous events (`internal/schedule/scheduler.go:95-311`); `modelprice.Refresher` holds `r.mu` during Postgres I/O (`internal/modelprice/prices.go:125-222`).
- **Data integrity in `brain`:** `DedupeFacts` unbounded O(N²) self-join + `pickSurvivor` panic + missing `deleted_at IS NULL` (`internal/brain/dedup.go:274-444`); `DeleteGoal` soft-deletes without cascading children (`internal/brain/goal.go:400-413`); `storeRelationship`/`recordRetraction` duplicate-insert TOCTOU (`internal/brain/consolidate_graph.go:192-221`, `internal/brain/retract.go:144-167`); `autoSupersede` non-transactional + counts errors (`internal/brain/contradiction.go:119-206`); `consolidateToPatterns` advances checkpoint when `rels == 0` (`internal/brain/consolidate_graph.go:342-345`); `MergeEntities`/`RenameEntity` dry runs execute real `UPDATE`s (`internal/brain/entity_merge.go:94-114`, `internal/brain/entity_rename.go:70-93`); `Export` holds DB conn open while streaming (`internal/brain/export.go:101-161`); `consolidateNamespace` saves progress with unbounded `context.Background()` (`internal/brain/consolidate.go:296-319`).
- **Capture & CLI reliability:** `BuildEpisodes` clips before redacting and `redact.go` lacks `cxq_pat_`/`ASIA`/hex/base64 rules (`internal/capture/episodes.go:136-152`, `internal/capture/redact.go:26-44`); stale-lock TOCTOU (`internal/capture/lock.go:36-56`); cross-process race in `VibeTurnStore` (`internal/capture/vibe.go:75-185`); destructive Vibe `hooks.toml` reinstall/uninstall (`cmd/cli/hook_vibe_install.go:112-178`); non-atomic/world-readable writes in `connect.go`, `transfer.go`, `hook_install.go`, `hook_opencode_install.go`; unbounded transcript/chunk reads (`transcript.go:38`, `vibe_desktop.go:108,131`); missing graceful shutdown in `mcpServeCmd` (`cmd/cli/mcp.go:427-441`); bearer tokens over unvalidated HTTP URLs.
- **Reasoner, metrics & HTTP hardening:** `ReasonPatterns` duplicate source IDs bypass recurrence check (`internal/reasoner/extract.go:444-456`); `OpenAI.chat` records `success=true` on failed generations (`internal/reasoner/openai.go:152-187`); `reasoner`/`embedder`/`reranker` lack explicit client timeout and `baseURL` validation; `benchmark.LLMJudge` prompt injection & silent fallback distortion (`internal/benchmark/judge.go:53-116`); `embedder.Cached` leader context cancellation poisons waiters (`internal/embedder/cache.go:51-66`); unbounded `namespace`/`model` Prometheus labels (`internal/observability/metrics.go:17-67`); `fetchMetricSamples` missing `io.LimitReader` and redirect guards (`internal/webui/metrics.go:105-137`); silent fail-open defaults for `CORTEXIQ_API_TOKEN(S)` / `CORTEXIQ_ENCRYPTION_KEY` (`internal/config/config.go:76-83`, `internal/bootstrap/bootstrap.go:126-135`); unbounded `generateMentalModelInBackground` (`internal/webui/ops.go:134-160`); missing `cancel` for `prices.Start` (`internal/bootstrap/bootstrap.go:158-202`).

---

## Low

- `internal/llmreg/crypto.go:60,64-68,88`: `nil` AAD (row-swap risk at DB level) and silent fallback to plaintext legacy rows when encryption key is set.
- `internal/webui/webui.go:151-159`: Missing `Content-Security-Policy` and `Strict-Transport-Security`.
- `internal/webui/login.go:56-67,255-261`: Allows non-loopback `http://` `publicURL` without `Secure` cookies; magic link secret in URL query string; form POSTs lack `http.MaxBytesReader`.
- `internal/webui/webui.go:189-216`: Unbounded `bytes.Buffer` in `namespacePaths`.
- `internal/webui/ops.go:321-326`: `r.ContentLength > 0` skips chunked `{"async": true}` requests.
- `internal/webui/memory.go:248-252,354-355`: Caller-supplied `actor` allows retraction audit-log spoofing.
- `internal/webui/models.go:263-269`: Live triage swap ignores `TriageMaxTokens` / `WithLimitEnv`.
- `cmd/cli/server.go:125-131`, `cmd/cli/serve_all.go:78-85`: Missing `WriteTimeout`/`MaxHeaderBytes`, silent shutdown timeout.
- `internal/oauth/token.go:128-137`: Non-atomic access/refresh token insertion.
- `internal/oauth/oauth.go:216-228`: `principalFor` doesn't verify `t.Resource` audience.
- `internal/account/account.go:76-114,216-253`, `internal/account/signup.go:18-79`: Non-atomic DB create/signup link consumption, `NewLoginLink`/`NewSignupLink` rely on caller email normalization + TOCTOU on `linksPerWindow`, `Redeem` omits `unlimited`/`admin` in `RETURNING`.
- `internal/mailer/smtp.go:38-40,77,104-115`: Display-name recipient acceptance, unvalidated `From`, CRLF doubling.
- `internal/oauth/cimd.go:196-202`, `register.go:139-154`, `authorize.go:399-405`: CIMD `ClientName` skips `cleanName()`; byte truncation can split UTF-8.
- `cmd/cli/hook_detach_windows.go:13`: Mutually exclusive `DETACHED_PROCESS` and `CREATE_NO_WINDOW`.
- `internal/capture/vibe_desktop.go:272-275,361-364`: Swallows non-contention lock errors; doesn't record `Skipped` hashes.
- `internal/capture/config.go:137-177`: `readLegacyEnv` stops on first existing `.env`; `writeAtomic` omits `Sync()`.
- `cmd/cli/hook_opencode_install.go:258,367`, `cmd/cli/hook_vibe_install.go:63`: Literal `"~"` fallback on `UserHomeDir()` error; `RemoveAll(pluginDir)` on uninstall.
- `cmd/cli/mcp_tools_reasoning.go:177-183`, `cmd/cli/hypothesis.go:28-35`: Invalid `source_fact_ids` silently dropped.
- `internal/benchmark/runner.go:305-326,86,99`, `dataset.go:26-30`, `judge.go:120-152`: Slug collisions, substring error swallowing, unbounded dataset reader, short expected tokens dropped in `fallbackScore`.
- `internal/llmreg/models.go:128-137`: 401/403 detected by substring match.
- `internal/modelprice/prices.go:79-100,136`: `bySource` keyed by `Name` instead of `BaseURL`.
- `internal/reasoner/reasoning_stages.go:211-214`, `parse.go:273-289`: `break` inside `switch`; naive `arrayAfterKey` substring scan.
- `internal/observability/metrics.go:140-150,197-198`: Missing startup zero-init stages; non-atomic `Reset()+Set(1)`.
- `internal/brain/write_jobs.go:166-168`: `=` instead of `IS NOT DISTINCT FROM` for nullable `namespace_id`.
- `internal/brain/consolidate_failure.go:112-123`: Unvalidated LLM `FailureID` and unembedded episodes.
- `internal/brain/recall.go:226-261,510-517`: Last-wins vs first-wins config comment mismatch; embeds before resolving namespaces; `recallWork` ignores window bounds.
- `internal/brain/export.go:274-283,377-379`, `hypothesis.go:389-394`: `NaN` confidence in `decodeRecord`; `GetHypothesis` omits `SupportFacts`/`SupportEpisodes`/`markManualRevivalOnly`.
- `internal/brain/brain.go:308`, `consolidate_facts.go:117`: `b.triage` bypasses `budgetReasoner`.
