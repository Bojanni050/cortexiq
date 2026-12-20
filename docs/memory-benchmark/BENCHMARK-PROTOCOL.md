# BENCHMARK-PROTOCOL.md — CortexIQ vs Hindsight, one identical protocol

**Purpose:** an A/B measurement between **CortexIQ** and **Hindsight** on the
same memory tasks, where every variable that can be pinned is pinned. This
protocol is *not* for comparing either system against third-party published
scores: Hindsight's SOTA claim follows their own published harness
(benchmarks.hindsight.ai), and numbers are only comparable under identical
harnesses. This is precisely the harness-identical pair this package provides.

Both runners are proven to score identically: the judge code, prompts and
scoring in `run_hindsight.py` are ported 1:1 from
`cortexiq/internal/benchmark/` (the `--self-test` cases are the Go unit tests).

## 1. Pinned — identical by construction

| Variable | Value | Enforced by |
|---|---|---|
| Dataset | one shared-format JSON, produced by `convert_longmemeval.py` | both runners read the same file |
| Session rendering | byte-identical `formatSession` (Go `runner.go`): `[Conversation on <date>]` header, `User:` / `Assistant:` lines | port verified by self-test |
| Ingestion granularity | ONE retain/episode per session; timestamp = session date (normalized `YYYY-MM-DD`) | both runners |
| Answering operation | `reflect` (both systems' deep-read op), one call per question | both runners |
| Judge — exact match | case-insensitive, trimmed, full equality | ported from `types.go` |
| Judge — LLM | the same `judgeSystemPrompt` verbatim, the same user prompt, the same JSON parsing incl. fallback heuristic | ported from `judge.go` |
| Judge model | **one and the same model for both systems in a run** (`JUDGE_MODEL` / CortexIQ reasoner binding) | protocol requirement; record it |
| Scoring | accuracy = fraction of judge scores ≥ 0.5; plus avg judge score, exact-match rate, per-category breakdown | both runners, same report schema |
| Isolation | one bank (Hindsight) / namespace (CortexIQ) per item, prefixed `bench-` | both runners |

## 2. Recorded — differing by design, must be written down

These are system configuration, not harness variables. Record them in the
published report; do not silently change them mid-matrix.

| Variable | CortexIQ | Hindsight |
|---|---|---|
| Extraction/consolidation model | `llm_bindings` reasoner | `HINDSIGHT_API_LLM_*` |
| Embeddings | configured embedding model | `hs-embed-1` or configured |
| Reranker | Jina (or off) | `hs-rerank-1` / `enable_reranking` |
| BM25 / graph arms | on (weighted per question shape) | on (part of 4-arm recall) |

**Run the matrix twice per system:** once *bare* (reranker off, defaults) and
once *tuned* (each system's best configuration), and report both. Comparing one
system's tuned configuration against the other's bare one is the classic
benchmark lie; the protocol forbids it.

## 3. Known asymmetries — and how this protocol handles them

1. **Consolidation timing.** CortexIQ's harness consolidates synchronously
   (`brain.Consolidate` after ingest, then answers). Hindsight consolidates in
   the background, so the runner waits `--settle` seconds (default 30) after
   the last retain of an item before its first question. Calibrate the settle
   time once per deployment (Hindsight exposes consolidation lifecycle
   events); if in doubt, raise it — an unconsolidated Hindsight bank measures
   ingestion latency, not memory.
2. **Temporal questions.** CortexIQ's harness passes the parsed `question_date`
   as a temporal bound into `reflect`; the Hindsight runner passes the question
   text as-is (the client's reflect does not expose an explicit time bound).
   Both get the same date *inside the retained episodes*, so the difference is
   one system receiving a hint the other must infer. This is a real, disclosed
   asymmetry — report the `temporal-reasoning` category separately and note it.
3. **Judge binding.** CortexIQ's harness judges with its bound reasoner, not a
   free choice: bind the same model the Hindsight run uses as judge.

## 4. Run matrix

| Stage | Dataset | Items / questions | Purpose |
|---|---|---|---|
| 0 | `--self-test` + `--dry-run` on smoke25 | — | harness integrity, no cost |
| 1 | `longmemeval_oracle_smoke25.shared.json` | 25 | end-to-end wiring on both servers |
| 2 | `longmemeval_oracle.shared.json` | 500 | the comparable headline run |
| 3 | `longmemeval_s` (full haystacks) | 500 | scale/needle-in-haystack stress |

Stage 2 is the run that makes "on par" a measured claim: same 500 questions,
same rendering, same judge. Stage 3 answers whether it holds under adversarial
haystack size (LongMemEval S conversations).

Rough cost per system per stage-2 run: ~950 retains (extraction LLM) +
500 reflects + 500 judge calls. Budget accordingly; the smoke stage exists so
you can price a single item before committing to 500.

## 5. Commands

### Prepare the dataset (once)

```bash
# any LongMemEval split; oracle is 15 MB, S is ~278 MB
curl -sSL "https://huggingface.co/datasets/xiaowu0162/longmemeval/resolve/main/longmemeval_oracle" -o longmemeval_oracle.json
python3 convert_longmemeval.py longmemeval_oracle.json --out longmemeval_oracle.shared.json
python3 convert_longmemeval.py longmemeval_oracle.json --limit 25 --name longmemeval_oracle_smoke25 --out longmemeval_oracle_smoke25.shared.json
```

### CortexIQ side

```bash
# fresh instance, not production — benchmark writes benchmark data
docker compose up -d && cortexiq benchmark run \
  --dataset longmemeval_oracle.shared.json --llm-judge --max-items 500
# record: llm_bindings (reasoner = judge model), embeddings, reranker state
```

### Hindsight side

```bash
docker run -it --name hindsight -p 8888:8888 -p 9999:9999 \
  -e HINDSIGHT_API_LLM_API_KEY=$OPENAI_API_KEY images.hindsight.ai/hindsight:latest
pip install hindsight-client

python3 run_hindsight.py --dataset longmemeval_oracle.shared.json \
  --base-url http://localhost:8888 --judge \
  --judge-model <same model as the CortexIQ judge> --settle 30
```

### What a publishable result contains

- both report JSONs (identical schema: `accuracy`, `average_judge_score`,
  `exact_match_rate`, `average_latency_ms`, `by_category`);
- the pinned variables: dataset name, judge model, settle time;
- the recorded variables per system: extraction model, embeddings, reranker;
- both passes (bare and tuned) per system, clearly labelled;
- the disclosed asymmetries from §3, restated in one sentence each.

## 6. What this benchmark does *not* claim

A win here says: on LongMemEval-style conversation-memory questions, under this
judge, system A scored higher than system B. It does not transfer to
production-recall quality, multi-agent writes, deletion semantics, hypothesis
discipline, or cost — those are different measurements, and several of them
are exactly where CortexIQ's design diverges from Hindsight on purpose.
