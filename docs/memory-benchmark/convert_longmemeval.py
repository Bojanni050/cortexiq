#!/usr/bin/env python3
"""Convert a LongMemEval dataset file to the shared benchmark format.

LongMemEval (https://huggingface.co/datasets/xiaowu0162/LongMemEval) items:

    {
      "question_id": ..., "question": ..., "answer": ...,
      "question_type": ..., "question_date": "2023/04/10 (Mon) 23:07",
      "haystack_sessions": [[{"role": "user", "content": "...", "has_answer": true}, ...], ...],
      "haystack_dates": ["2023/03/15 (Wed) 14:22", ...],
      "haystack_session_ids": ["sess_0", ...]
    }

Output: the shared format both harnesses read (CortexIQ `eval/benchmark`
`internal/benchmark/dataset.go`; see eval/benchmark/README.md):

    {
      "name": "longmemeval_oracle",
      "items": [
        {
          "question_id": ...,
          "haystack_sessions": [
            {"id": "sess_0", "date": "2023-03-15",
             "turns": [{"role": "user", "content": "..."}]}
          ],
          "qa_pairs": [
            {"id": ..., "category": <question_type>,
             "question": ..., "answer": ..., "question_date": "2023-04-10"}
          ]
        }
      ]
    }

Dates are normalized to YYYY-MM-DD because both harnesses parse that
(CortexIQ `parseSessionDate` accepts YYYY-MM-DD or RFC3339).

Usage:
    python3 convert_longmemeval.py longmemeval_oracle.json \
        --out longmemeval_oracle.shared.json [--limit 25] [--name NAME]
"""
import argparse
import json
import re
import sys

DATE_RE = re.compile(r"(\d{4})[/-](\d{2})[/-](\d{2})")


def normalize_date(raw):
    """'2023/03/15 (Wed) 14:22' -> '2023-03-15'; None if unparseable."""
    if not raw:
        return ""
    m = DATE_RE.search(str(raw))
    if not m:
        return ""
    return f"{m.group(1)}-{m.group(2)}-{m.group(3)}"


def convert_item(item, idx):
    sessions_raw = item.get("haystack_sessions") or []
    dates = item.get("haystack_dates") or []
    sids = item.get("haystack_session_ids") or []

    sessions = []
    for i, turns in enumerate(sessions_raw):
        sid = sids[i] if i < len(sids) else f"sess_{i}"
        date = normalize_date(dates[i]) if i < len(dates) else ""
        out_turns = []
        for t in turns:
            role = t.get("role", "user")
            content = t.get("content", "")
            if role and content:
                out_turns.append({"role": role, "content": content})
        sessions.append({"id": str(sid), "date": date, "turns": out_turns})

    q = {
        "id": str(item.get("question_id", f"q-{idx}")),
        "category": item.get("question_type", "uncategorized"),
        "question": item.get("question", ""),
        "answer": item.get("answer", ""),
        "question_date": normalize_date(item.get("question_date")),
    }
    return {
        "question_id": str(item.get("question_id", f"item-{idx}")),
        "haystack_sessions": sessions,
        "qa_pairs": [q],
    }


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("input", help="LongMemEval JSON file (list of items)")
    ap.add_argument("--out", required=True, help="output shared-format JSON")
    ap.add_argument("--limit", type=int, default=0, help="take only the first N items (0 = all)")
    ap.add_argument("--name", default=None, help="dataset name (default: derived from input filename)")
    args = ap.parse_args()

    with open(args.input, encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, list):
        sys.exit(f"expected a JSON list of items, got {type(data).__name__}")

    items = data[: args.limit] if args.limit else data
    converted = [convert_item(it, i) for i, it in enumerate(items)]

    name = args.name or re.sub(r"[^a-z0-9]+", "_", args.input.rsplit("/", 1)[-1].lower()).strip("_")
    out = {"name": name, "items": converted}

    n_sessions = sum(len(it["haystack_sessions"]) for it in converted)
    n_q = sum(len(it["qa_pairs"]) for it in converted)
    bad_dates = sum(
        1 for it in converted for s in it["haystack_sessions"]
        if s["date"] == "" and s["turns"]
    )
    with open(args.out, "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False)

    print(f"wrote {args.out}: {len(converted)} items, {n_sessions} sessions, {n_q} questions")
    if bad_dates:
        print(f"warning: {bad_dates} sessions with an unparseable date (ingested with no occurred_at)")
    cats = {}
    for it in converted:
        for q in it["qa_pairs"]:
            cats[q["category"]] = cats.get(q["category"], 0) + 1
    print("categories:", ", ".join(f"{k}={v}" for k, v in sorted(cats.items())))


if __name__ == "__main__":
    main()
