#!/usr/bin/env python3
"""run_hindsight.py — run the shared benchmark dataset against Hindsight,
protocol-identical to CortexIQ's `internal/benchmark` harness so the two
reports are directly comparable.

Mirrored from the Go harness (cortexiq/internal/benchmark/):
  * formatSession   — byte-identical session rendering (runner.go formatSession)
  * ingestion       — ONE retain per session, timestamp = session date
  * answering       — reflect (per question)
  * ExactMatchJudge — case-insensitive, trimmed, full equality (types.go)
  * LLMJudge        — the same judgeSystemPrompt verbatim, the same user
                      prompt, the same response parsing incl. fallback
                      heuristic (judge.go)
  * report schema   — the same BenchmarkReport field names (types.go);
                      accuracy = fraction of judge scores >= 0.5

Requires: pip install hindsight-client  (only outside --dry-run/--self-test)
Judge LLM: any OpenAI-compatible endpoint via JUDGE_API_BASE / JUDGE_API_KEY /
JUDGE_MODEL. The SAME judge model must be configured for both systems in a
comparison run (see BENCHMARK-PROTOCOL.md).

Usage:
    python3 run_hindsight.py --dataset longmemeval_oracle.shared.json \
        --base-url http://localhost:8888 [--max-items 25] [--settle 30]
    python3 run_hindsight.py --dry-run --dataset ...        # plan only, no network
    python3 run_hindsight.py --self-test                     # ported judge tests
"""
import argparse
import json
import os
import re
import sys
import time
import urllib.request

# --------------------------------------------------------------------- formatSession
# runner.go:
#   [Conversation on %s]\n   (only when a date exists)
#   %s: %s\n                    (Role: content, role has first letter capitalised)
#   then TrimSpace

def format_session(s):
    out = []
    if s.get("date"):
        out.append(f"[Conversation on {s['date']}]\n")
    for turn in s.get("turns", []):
        role = turn.get("role", "user")
        role = (role[:1].upper() + role[1:]) if role else role
        out.append(f"{role}: {turn.get('content', '')}\n")
    return "".join(out).strip()


# --------------------------------------------------------------------- judges

class ExactMatchJudge:
    """types.go ExactMatchJudge: 1.0 for case-insensitive trimmed full equality."""

    def judge(self, expected, generated):
        e = (expected or "").strip()
        g = (generated or "").strip()
        return 1.0 if e.casefold() == g.casefold() else 0.0


def word_set(text):
    """judge.go wordSet: lowercase alphanumeric words of length > 2."""
    words = re.findall(r"[a-z0-9]+", (text or "").lower())
    return {w for w in words if len(w) > 2}


def fallback_score(expected, generated):
    """judge.go fallbackScore: Jaccard-like intersection over union."""
    ew, gw = word_set(expected), word_set(generated)
    if not ew:
        return 0.0
    matches = len(ew & gw)
    union = len(ew) + len(gw) - matches
    return (matches / union) if union else 0.0


JUDGE_SYSTEM_PROMPT = """You are a strict answer evaluator. You compare a generated answer against the expected (gold) answer and score how correct the generated answer is.

Scoring rules:
- 1.0: The generated answer is fully correct and contains all key information from the expected answer.
- 0.75: The generated answer is mostly correct but misses a minor detail or is slightly imprecise.
- 0.5: The generated answer is partially correct — it has some right information but misses key points.
- 0.25: The generated answer is mostly wrong — it has a grain of truth but is largely incorrect.
- 0.0: The generated answer is completely wrong or says it doesn't know when the expected answer has the information.

You must respond with ONLY a JSON object:
{"score": <0.0-1.0>, "reasoning": "<one sentence explaining the score>"}

No explanation outside the JSON. No markdown. Just the JSON object."""


def parse_judge_response(resp):
    """judge.go parseJudgeResponse: strip ``` blocks, find {...}, parse, clamp."""
    text = (resp or "").strip()
    if text.startswith("```"):
        idx = text.find("\n")
        if idx >= 0:
            text = text[idx + 1:]
        text = text.strip()
        if text.endswith("```"):
            text = text[:-3].strip()
    start, end = text.find("{"), text.rfind("}")
    if start < 0 or end < start:
        raise ValueError("no JSON object found in response")
    jr = json.loads(text[start:end + 1])
    if "score" not in jr:
        raise ValueError("no score in JSON")
    score = float(jr["score"])
    score = max(0.0, min(1.0, score))
    return score, str(jr.get("reasoning", ""))


class LLMJudge:
    """judge.go LLMJudge, against an OpenAI-compatible endpoint."""

    def __init__(self, base, key, model):
        self.base = base.rstrip("/")
        self.key = key
        self.model = model

    def chat(self, system, user):
        req = urllib.request.Request(
            f"{self.base}/chat/completions",
            data=json.dumps({
                "model": self.model,
                "messages": [{"role": "system", "content": system},
                             {"role": "user", "content": user}],
                "max_tokens": 512,
            }).encode(),
            headers={"Content-Type": "application/json",
                     "Authorization": f"Bearer {self.key}"},
        )
        with urllib.request.urlopen(req, timeout=120) as r:
            body = json.load(r)
        return body["choices"][0]["message"]["content"]

    def judge(self, question, expected, generated):
        if not (generated or "").strip():
            return 0.0, "empty answer"
        prompt = (f"Question: {question}\n\nExpected answer: {expected}\n\n"
                  f"Generated answer: {generated}\n\nScore the generated answer.")
        try:
            resp = self.chat(JUDGE_SYSTEM_PROMPT, prompt)
        except Exception as e:  # judge unreachable: same contract as Go? Go errors out.
            raise RuntimeError(f"judge LLM call: {e}") from e
        try:
            return parse_judge_response(resp)
        except Exception:
            return fallback_score(expected, generated), "fallback heuristic (LLM response unparseable)"


# --------------------------------------------------------------------- hindsight client

def extract_answer(result):
    """Best-effort answer extraction: reflect()'s shape varies by client version."""
    for key in ("content", "text", "answer", "response", "result"):
        v = getattr(result, key, None)
        if isinstance(v, str) and v.strip():
            return v
        if isinstance(result, dict) and isinstance(result.get(key), str) and result[key].strip():
            return result[key]
    if isinstance(result, str):
        return result
    return json.dumps(getattr(result, "model_dump", result.__dict__)()
                      if hasattr(result, "model_dump") else result, default=str)


class HindsightClientAdapter:
    def __init__(self, base_url):
        from hindsight_client import Hindsight  # noqa: import failure surfaces as a clear error
        self.client = Hindsight(base_url=base_url)

    def retain(self, bank_id, content, timestamp):
        self.client.retain(bank_id=bank_id, content=content, timestamp=timestamp)

    def reflect(self, bank_id, query):
        return self.client.reflect(bank_id=bank_id, query=query)

    def recall(self, bank_id, query):
        return self.client.recall(bank_id=bank_id, query=query)


# --------------------------------------------------------------------- runner

def slugify(s):
    return re.sub(r"[^a-z0-9]+", "-", str(s).lower()).strip("-")[:48] or "item"


def run_item(client, item, cfg):
    bank_id = f"{cfg.bank_prefix}{slugify(item['question_id'])}"
    result = {"item_id": item["question_id"], "questions": [],
              "ingested_episodes": 0, "duration_ms": 0}
    t0 = time.time()
    for s in item.get("haystack_sessions", []):
        content = format_session(s)
        if not content:
            continue
        client.retain(bank_id, content, s.get("date") or None)
        result["ingested_episodes"] += 1

    # CortexIQ's harness consolidates synchronously after ingest; Hindsight
    # consolidates in the background, so the protocol waits a fixed settle
    # time before the first question (see BENCHMARK-PROTOCOL.md).
    time.sleep(cfg.settle)

    for q in item.get("qa_pairs", []):
        qr = {"question_id": q.get("id"), "category": q.get("category"),
              "question": q.get("question"), "expected_answer": q.get("answer"),
              "generated_answer": "", "sources": [], "judge_score": 0.0,
              "judge_reasoning": "", "exact_match": False, "duration_ms": 0,
              "error": ""}
        tq = time.time()
        try:
            raw = (client.reflect(bank_id, q["question"]) if cfg.mode == "reflect"
                   else client.recall(bank_id, q["question"]))
            answers = raw if isinstance(raw, list) else [raw]
            qr["generated_answer"] = extract_answer(answers[0]) if answers else ""
            qr["sources"] = [getattr(a, "memory_id", None) or getattr(a, "id", None)
                             or (a.get("memory_id") if isinstance(a, dict) else None)
                             for a in answers if a is not None]
            qr["sources"] = [str(s) for s in qr["sources"] if s]
            if len(answers) > 1:  # recall returns a list; join short results
                joined = "; ".join(extract_answer(a) for a in answers[:5] if str(extract_answer(a)).strip())
                if joined and cfg.mode == "recall":
                    qr["generated_answer"] = joined
        except Exception as e:
            qr["error"] = str(e)[:500]
        qr["duration_ms"] = int((time.time() - tq) * 1000)
        if not qr["error"]:
            qr["exact_match"] = cfg.exact.judge(q["answer"], qr["generated_answer"]) == 1.0
            if cfg.llm is not None:
                try:
                    score, reasoning = cfg.llm.judge(q["question"], q["answer"], qr["generated_answer"])
                    qr["judge_score"], qr["judge_reasoning"] = score, reasoning
                except Exception as e:
                    qr["error"] = f"judge: {e}"[:500]
        result["questions"].append(qr)
    result["duration_ms"] = int((time.time() - t0) * 1000)
    return result


def summarize(results):
    all_q = [q for r in results for q in r["questions"]]
    errors = sum(1 for q in all_q if q["error"])
    judged = [q for q in all_q if not q["error"]]
    by_cat = {}
    for q in judged:
        c = by_cat.setdefault(q["category"], {"questions": 0, "correct": 0, "score_sum": 0.0})
        c["questions"] += 1
        c["correct"] += 1 if q["judge_score"] >= 0.5 else 0
        c["score_sum"] += q["judge_score"]
    n = len(judged)
    return {
        "questions": len(all_q),
        "accuracy": (sum(1 for q in judged if q["judge_score"] >= 0.5) / n) if n else 0.0,
        "average_judge_score": (sum(q["judge_score"] for q in judged) / n) if n else 0.0,
        "exact_match_rate": (sum(1 for q in judged if q["exact_match"]) / n) if n else 0.0,
        "average_latency_ms": (sum(q["duration_ms"] for q in judged) / n) if n else 0.0,
        "total_episodes": sum(r["ingested_episodes"] for r in results),
        "errors": errors,
        "by_category": {
            cat: {"questions": c["questions"],
                  "accuracy": c["correct"] / c["questions"] if c["questions"] else 0.0,
                  "avg_score": c["score_sum"] / c["questions"] if c["questions"] else 0.0}
            for cat, c in by_cat.items()
        },
    }


def main():
    ap = argparse.ArgumentParser(description="protocol-identical Hindsight benchmark runner")
    ap.add_argument("--dataset", help="shared-format dataset JSON")
    ap.add_argument("--base-url", default="http://localhost:8888")
    ap.add_argument("--max-items", type=int, default=0)
    ap.add_argument("--settle", type=int, default=30,
                    help="seconds to wait after ingest, before the first question (async consolidation)")
    ap.add_argument("--mode", choices=["reflect", "recall"], default="reflect")
    ap.add_argument("--bank-prefix", default="bench-")
    ap.add_argument("--judge", action="store_true", help="use the LLM judge (else judge_score=0)")
    ap.add_argument("--judge-api-base", default=os.environ.get("JUDGE_API_BASE", "https://api.openai.com/v1"))
    ap.add_argument("--judge-api-key", default=os.environ.get("JUDGE_API_KEY", ""))
    ap.add_argument("--judge-model", default=os.environ.get("JUDGE_MODEL", ""))
    ap.add_argument("--out", default=None)
    ap.add_argument("--dry-run", action="store_true", help="validate + print the plan, no network")
    ap.add_argument("--self-test", action="store_true", help="run the ported judge tests and exit")
    cfg = ap.parse_args()

    if cfg.self_test:
        return self_test()

    if not cfg.dataset:
        ap.error("--dataset is required (or use --self-test)")

    with open(cfg.dataset, encoding="utf-8") as f:
        dataset = json.load(f)
    items = dataset["items"][: cfg.max_items] if cfg.max_items else dataset["items"]
    bad = []
    for it in items:
        if not it.get("qa_pairs"):
            bad.append(f"{it.get('question_id')}: no qa_pairs")
    if bad:
        sys.exit("invalid dataset: " + "; ".join(bad))

    if cfg.dry_run:
        n_sessions = sum(len(it.get("haystack_sessions", [])) for it in items)
        n_q = sum(len(it.get("qa_pairs", [])) for it in items)
        print(f"plan: {len(items)} items, {n_sessions} retains, {n_q} questions, mode={cfg.mode}")
        sample = format_session(items[0]["haystack_sessions"][0])
        print("--- first episode as it will be retained (formatSession) ---")
        print("\n".join(sample.split("\n")[:4]))
        return 0

    cfg.exact = ExactMatchJudge()
    cfg.llm = None
    if cfg.judge:
        if not (cfg.judge_api_key and cfg.judge_model):
            ap.error("--judge needs --judge-api-key/--judge-model (or JUDGE_API_KEY/JUDGE_MODEL)")
        cfg.llm = LLMJudge(cfg.judge_api_base, cfg.judge_api_key, cfg.judge_model)

    try:
        client = HindsightClientAdapter(cfg.base_url)
    except ImportError:
        sys.exit("pip install hindsight-client  (needed outside --dry-run/--self-test)")

    results = []
    t0 = time.time()
    for it in items:
        print(f"  item {it['question_id']}...", file=sys.stderr)
        results.append(run_item(client, it, cfg))

    report = {
        "name": dataset.get("name"),
        "started_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t0)),
        "duration_ms": int((time.time() - t0) * 1000),
        "items": len(items),
        "questions": sum(len(r["questions"]) for r in results),
        "results": results,
        "summary": summarize(results),
        "config": {
            "bank_prefix": cfg.bank_prefix, "settle_seconds": cfg.settle,
            "mode": cfg.mode, "judge_model": cfg.judge_model or None,
            "max_items": cfg.max_items, "keep": True,
        },
    }
    out = cfg.out or f"hindsight_{dataset.get('name', 'report')}.json"
    with open(out, "w", encoding="utf-8") as f:
        json.dump(report, f, indent=2, ensure_ascii=False)
    s = report["summary"]
    print(f"\n{name}: {s['questions']} questions | accuracy {s['accuracy']:.3f} | "
          f"avg judge {s['average_judge_score']:.3f} | exact {s['exact_match_rate']:.3f} | "
          f"errors {s['errors']}")
    print(f"report: {out}")
    return 0


# --------------------------------------------------------------------- self-test
# Cases ported 1:1 from cortexiq/internal/benchmark/benchmark_test.go so both
# implementations are proven to score the same.

def self_test():
    ok = True

    def check(name, cond, detail=""):
        nonlocal ok
        print(f"  {'ok  ' if cond else 'FAIL'} {name}{(' — ' + detail) if (detail and not cond) else ''}")
        ok = ok and cond

    # ExactMatchJudge (benchmark_test.go: exact match / case / trim)
    j = ExactMatchJudge()
    check("exact: Amsterdam == Amsterdam", j.judge("Amsterdam", "Amsterdam") == 1.0)
    check("exact: case-insensitive", j.judge("amsterdam", "Amsterdam") == 1.0)
    check("exact: trimmed", j.judge(" Amsterdam ", "Amsterdam") == 1.0)
    check("exact: different answers", j.judge("Amsterdam", "Rotterdam") == 0.0)

    # parseJudgeResponse (benchmark_test.go:139-148)
    check("parse: plain json", parse_judge_response('{"score": 0.85, "reasoning": "mostly correct"}') == (0.85, "mostly correct"))
    check("parse: markdown block", parse_judge_response('```json\n{"score": 0.5, "reasoning": "partial"}\n```') == (0.5, "partial"))
    check("parse: surrounding text", parse_judge_response('Here is my evaluation: {"score": 0.9, "reasoning": "good"} done.') == (0.9, "good"))
    check("parse: integer score", parse_judge_response('{"score": 1, "reasoning": "perfect"}') == (1.0, "perfect"))
    check("parse: clamps >1", parse_judge_response('{"score": 3, "reasoning": "x"}')[0] == 1.0)
    try:
        parse_judge_response("no json here")
        check("parse: rejects json-less", False)
    except ValueError:
        check("parse: rejects json-less", True)

    # fallbackScore — the four real cases from benchmark_test.go:172-177
    for name, exp, gen, lo, hi in [
        ("identical", "the cat sat on the mat", "the cat sat on the mat", 1.0, 1.0),
        ("no overlap", "the cat sat", "dogs run fast", 0.0, 0.1),
        ("partial overlap", "the cat sat on the mat", "the cat ran fast", 0.1, 0.6),
        ("empty expected", "", "something", 0.0, 0.0),
    ]:
        fb = fallback_score(exp, gen)
        check(f"fallback: {name} in [{lo}, {hi}]", lo <= fb <= hi, f"got {fb}")

    # formatSession (runner.go) — byte-identical rendering
    session = {"id": "s1", "date": "2025-01-15",
               "turns": [{"role": "user", "content": "Hi"},
                         {"role": "assistant", "content": "Hello!"}]}
    want = "[Conversation on 2025-01-15]\nUser: Hi\nAssistant: Hello!"
    check("formatSession byte-identical", format_session(session) == want,
          repr(format_session(session)))

    print("self-test:", "PASS" if ok else "FAIL")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
