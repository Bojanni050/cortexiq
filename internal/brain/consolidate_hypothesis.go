// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

func (b *Brain) consolidateHypothesisEvidence(ctx context.Context, nsID int64, cp *models.ConsolidationProgress) (corroborated, autoRejected, updated, llmCalls int, errs []string) {
	// Everything below is the sweep's own doing, so the log names it as such
	// instead of falling back to whatever principal the scheduler ran under.
	ctx = WithActor(ctx, ActorConsolidator)

	rows, err := b.pool.Query(ctx,
		`SELECT id, namespace_id, content, confidence, status, verification_plan, method,
		 confirmed_fact_id, rejection_reason, source_fact_ids, tested_at, confirmed_at, rejected_at,
			 created_at, updated_at, deleted_at, counter_of, supported_by
		 FROM hypotheses WHERE namespace_id = $1 AND status IN ('proposed', 'testing', 'corroborated') AND deleted_at IS NULL`,
		nsID,
	)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch open hypotheses: %v", err))
		return
	}
	defer rows.Close()

	hypotheses, err := scanHypothesisRows(rows)
	if err != nil {
		errs = append(errs, fmt.Sprintf("scan hypotheses: %v", err))
		return
	}

	lapsedRows, err := b.pool.Query(ctx,
		`SELECT id, namespace_id, content, confidence, status, verification_plan, method,
		 confirmed_fact_id, rejection_reason, source_fact_ids, tested_at, confirmed_at, rejected_at,
			 created_at, updated_at, deleted_at, counter_of, supported_by
		 FROM hypotheses h WHERE namespace_id = $1 AND status = 'lapsed' AND deleted_at IS NULL
		   AND (SELECT count(*) FROM hypothesis_events e
		         WHERE e.hypothesis_id = h.id AND e.event = $3 AND e.actor = $4) < $5
		 ORDER BY updated_at DESC LIMIT $2`,
		nsID, revivalScan, HypothesisEventRevived, ActorConsolidator, maxAutoRevivals,
	)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch lapsed hypotheses: %v", err))
		return
	}
	lapsed, err := scanHypothesisRows(lapsedRows)
	lapsedRows.Close()
	if err != nil {
		errs = append(errs, fmt.Sprintf("scan lapsed hypotheses: %v", err))
		return
	}

	// Facts older than every belief in play are evidence for none of them, so
	// the cursor passes them instead of crawling through them a batch at a time.
	var oldest *time.Time
	for _, h := range append(slices.Clone(hypotheses), lapsed...) {
		if oldest == nil || h.CreatedAt.Before(*oldest) {
			oldest = &h.CreatedAt
		}
	}
	var history int64
	if err := b.pool.QueryRow(ctx,
		"SELECT COALESCE(max(id), 0) FROM facts WHERE namespace_id = $1 AND ($2::timestamptz IS NULL OR created_at <= $2)",
		nsID, oldest,
	).Scan(&history); err != nil {
		errs = append(errs, fmt.Sprintf("find fact history for hypotheses: %v", err))
		return
	}
	if history > cp.LastHypothesisFactID {
		cp.LastHypothesisFactID = history
	}

	if oldest == nil {
		return
	}

	factSQL, factArgs, err := b.queries.FetchFacts(nsID, cp.LastHypothesisFactID, 30)
	if err != nil {
		errs = append(errs, fmt.Sprintf("build fetch facts for hypotheses: %v", err))
		return
	}

	factRows, err := b.pool.Query(ctx, factSQL, factArgs...)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch facts for hypotheses: %v", err))
		return
	}
	defer factRows.Close()

	var facts []models.Fact
	for factRows.Next() {
		var f models.Fact
		if err := factRows.Scan(&f.ID, &f.NamespaceID, &f.Content, &f.Embedding, &f.EmbeddingModel, &f.Confidence, &f.Entity, &f.Property, &f.Value, &f.ValidFrom, &f.ValidUntil, &f.CreatedAt, &f.UpdatedAt); err != nil {
			errs = append(errs, fmt.Sprintf("scan fact for hypotheses: %v", err))
			continue
		}
		facts = append(facts, f)
	}
	if err := factRows.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("fact rows for hypotheses: %v", err))
		return
	}

	if len(facts) == 0 {
		return
	}

	recorded, err := b.factRecordedTimes(ctx, factIDsOf(facts))
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch fact times for hypotheses: %v", err))
		return
	}

	candidates, triggers := revivalCandidates(lapsed, facts, recorded)
	hypotheses = append(hypotheses, candidates...)

	// With nothing to ask (no belief older than these facts, or only lapsed ones
	// that match none of them) the cursor still moves.
	type judged struct {
		*reasoner.HypothesisEvidenceResult
		facts []models.Fact
		cited []int64
	}
	var results []judged
	for _, group := range groupByEvidence(hypotheses, facts, recorded) {
		llmCalls++
		answers, err := b.reasoner.ReasonHypothesisEvidence(ctx, group.hypotheses, group.facts)
		if err != nil {
			errs = append(errs, fmt.Sprintf("reason hypothesis evidence: %v", err))
			return
		}
		for _, a := range answers {
			// A verdict on a belief from another group was reached on facts that
			// may be older than that belief.
			if slices.ContainsFunc(group.hypotheses, func(h models.Hypothesis) bool { return h.ID == a.HypothesisID }) {
				cited := citedFactIDs(a.FactIDs, group.facts)
				// Support that names no fact it was shown cannot be counted or
				// checked, so it moves nothing.
				if a.Verdict == "supports" && len(cited) == 0 {
					log.Printf("hypothesis %d: ignoring support that names no fact of the batch", a.HypothesisID)
					continue
				}
				results = append(results, judged{a, group.facts, cited})
			}
		}
	}

	for _, r := range results {
		hyp, getErr := b.GetHypothesis(ctx, r.HypothesisID)
		if getErr != nil {
			continue
		}

		// A lapsed belief comes back only when the facts actually say something
		// about it; then the verdict applies to it like to any proposed one.
		if hyp.Status == "lapsed" {
			if r.Verdict != "supports" && r.Verdict != "weakens" && r.Verdict != "contradicts" {
				continue
			}
			revived, reviveErr := b.revive(ctx, r.HypothesisID, "new evidence: "+r.Reasoning,
				map[string]any{"verdict": r.Verdict, "trigger_fact_ids": triggers[r.HypothesisID]})
			if reviveErr != nil {
				errs = append(errs, fmt.Sprintf("revive hypothesis %d: %v", r.HypothesisID, reviveErr))
				continue
			}
			hyp = revived
		}

		switch {
		case r.Verdict == "supports" && r.Confidence >= b.config.HypothesisAutoConfirmThreshold && hyp.Status == "proposed":
			if _, statusErr := b.updateHypothesisStatus(ctx, r.HypothesisID, "testing", strPtr(r.Reasoning), verdictDetail(r.HypothesisEvidenceResult, r.facts, r.cited)); statusErr != nil {
				errs = append(errs, fmt.Sprintf("auto-transition hypothesis %d to testing: %v", r.HypothesisID, statusErr))
				continue
			}
			updated++

		// The consolidator stops at corroborated, whoever proposed the belief:
		// only an explicit confirmation turns it into a fact.
		case r.Verdict == "supports" && r.Confidence >= b.config.HypothesisAutoConfirmThreshold && hyp.Status == "testing":
			// A belief and the case against it must never both come out on top
			// of the same batch of evidence. When the counterpart already has,
			// this one stays under test.
			if settled, pairErr := b.counterpartIsSupported(ctx, hyp); pairErr != nil {
				errs = append(errs, fmt.Sprintf("check counterpart of hypothesis %d: %v", r.HypothesisID, pairErr))
				continue
			} else if settled {
				log.Printf("hypothesis %d: not corroborating, its counterpart already is", r.HypothesisID)
				if err := b.recordUnactedEvidence(ctx, hyp, r.HypothesisEvidenceResult, r.facts, r.cited, map[string]any{"blocked_by_counterpart": true}); err != nil {
					errs = append(errs, fmt.Sprintf("record evidence for hypothesis %d: %v", r.HypothesisID, err))
				}
				continue
			}
			if err := b.corroborateHypothesis(ctx, hyp, r.NewConfidence, r.cited, r.Reasoning, verdictDetail(r.HypothesisEvidenceResult, r.facts, r.cited)); err != nil {
				errs = append(errs, fmt.Sprintf("corroborate hypothesis %d: %v", r.HypothesisID, err))
				continue
			}
			corroborated++

		case r.Verdict == "contradicts" && r.Confidence >= b.config.HypothesisAutoRejectThreshold:
			reason := r.Reasoning
			// Rejecting is not something the machine does to a corroborated
			// belief: it goes back under test.
			if hyp.Status == "corroborated" {
				if reason == "" {
					reason = "contradicting evidence detected during consolidation"
				}
				confidence := min(hyp.Confidence, max(r.NewConfidence, 0))
				if err := b.demoteHypothesis(ctx, hyp, confidence, reason, verdictDetail(r.HypothesisEvidenceResult, r.facts, r.cited)); err != nil {
					errs = append(errs, fmt.Sprintf("demote hypothesis %d: %v", r.HypothesisID, err))
					continue
				}
				updated++
				continue
			}
			if reason == "" {
				reason = "Auto-rejected: contradicting evidence detected during consolidation"
			}
			_, rejectErr := b.RejectHypothesis(ctx, r.HypothesisID, reason)
			if rejectErr != nil {
				errs = append(errs, fmt.Sprintf("auto-reject hypothesis %d: %v", r.HypothesisID, rejectErr))
				continue
			}
			autoRejected++

		// Not sure enough to reject, but doubt was raised: without a trace the
		// belief would look like nothing had come in about it at all.
		case r.Verdict == "contradicts":
			if err := b.recordUnactedEvidence(ctx, hyp, r.HypothesisEvidenceResult, r.facts, r.cited, nil); err != nil {
				errs = append(errs, fmt.Sprintf("record evidence for hypothesis %d: %v", r.HypothesisID, err))
			}

		case r.Verdict == "supports" || r.Verdict == "weakens":
			// Only a supporting batch adds to the proof count. A weakening batch
			// is evidence too, but counting it as support would make a belief
			// look better the more it was doubted.
			detail := verdictDetail(r.HypothesisEvidenceResult, r.facts, r.cited)
			var tag interface{ RowsAffected() int64 }
			var err error
			if r.Verdict == "supports" {
				tag, err = b.pool.Exec(ctx,
					`UPDATE hypotheses
					    SET confidence = $2, updated_at = now(),
					        supported_by = ARRAY(SELECT DISTINCT unnest(supported_by || $3::bigint[]))
					  WHERE id = $1 AND status = $4 AND deleted_at IS NULL`,
					r.HypothesisID, r.NewConfidence, r.cited, hyp.Status,
				)
			} else {
				tag, err = b.pool.Exec(ctx,
					`UPDATE hypotheses SET confidence = $2, updated_at = now()
					  WHERE id = $1 AND status = $3 AND deleted_at IS NULL`,
					r.HypothesisID, r.NewConfidence, hyp.Status,
				)
			}
			if err != nil {
				errs = append(errs, fmt.Sprintf("update hypothesis %d confidence: %v", r.HypothesisID, err))
				continue
			}
			if tag.RowsAffected() == 0 {
				// Status changed or hypothesis was deleted concurrently; skip logging stale drift.
				continue
			}
			// A confidence that drifts without a trace is indistinguishable from
			// one that was edited by hand, so every shift lands in the log.
			reason := r.Reasoning
			if err := recordHypothesisEvent(ctx, b.pool, hypothesisEvent{
				HypothesisID:   r.HypothesisID,
				NamespaceID:    hyp.NamespaceID,
				Event:          HypothesisEventEvidence,
				StatusFrom:     strPtr(hyp.Status),
				StatusTo:       hyp.Status,
				ConfidenceFrom: &hyp.Confidence,
				ConfidenceTo:   &r.NewConfidence,
				Reason:         strPtr(reason),
				Detail:         detail,
			}); err != nil {
				errs = append(errs, fmt.Sprintf("record evidence for hypothesis %d: %v", r.HypothesisID, err))
				continue
			}
			updated++
		}
	}

	var maxFactID int64
	for _, f := range facts {
		if f.ID > maxFactID {
			maxFactID = f.ID
		}
	}
	if maxFactID > cp.LastHypothesisFactID {
		cp.LastHypothesisFactID = maxFactID
	}

	return
}

// evidenceFor returns the facts that can say anything about a belief: the ones
// observed after it. A belief is derived from what was already known, so older
// facts agree with it by construction. recorded holds when each fact's statement
// was made (factRecordedAt): an imported conversation from months ago is stored
// today but is not news. A fact missing from it counts from when it was stored.
func evidenceFor(h models.Hypothesis, facts []models.Fact, recorded map[int64]time.Time) []models.Fact {
	var out []models.Fact
	for _, f := range facts {
		at, ok := recorded[f.ID]
		if !ok {
			at = f.CreatedAt
		}
		if at.After(h.CreatedAt) && !slices.Contains(h.SourceFactIDs, f.ID) {
			out = append(out, f)
		}
	}
	return out
}

type evidenceGroup struct {
	hypotheses []models.Hypothesis
	facts      []models.Fact
}

// groupByEvidence puts the beliefs that may be judged on the same facts into one
// model call, and leaves out the ones no fact in the batch can speak to.
func groupByEvidence(hypotheses []models.Hypothesis, facts []models.Fact, recorded map[int64]time.Time) []evidenceGroup {
	var groups []evidenceGroup
	index := make(map[string]int)
	for _, h := range hypotheses {
		eligible := evidenceFor(h, facts, recorded)
		if len(eligible) == 0 {
			continue
		}
		key := fmt.Sprint(factIDsOf(eligible))
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, evidenceGroup{facts: eligible})
		}
		groups[i].hypotheses = append(groups[i].hypotheses, h)
	}
	return groups
}

// factRecordedTimes is factRecordedAt for a set of facts.
func (b *Brain) factRecordedTimes(ctx context.Context, ids []int64) (map[int64]time.Time, error) {
	rows, err := b.pool.Query(ctx,
		`SELECT f.id, `+factRecordedAt("f")+` FROM facts f WHERE f.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[int64]time.Time, len(ids))
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

// citedFactIDs keeps what the model named out of the facts it was shown.
func citedFactIDs(named []int64, shown []models.Fact) []int64 {
	out := []int64{}
	for _, f := range shown {
		if slices.Contains(named, f.ID) {
			out = append(out, f.ID)
		}
	}
	return out
}

// verdictDetail is what every logged verdict carries, whether it moved the
// belief or not, so the confidences can be compared across events.
func verdictDetail(r *reasoner.HypothesisEvidenceResult, facts []models.Fact, cited []int64) map[string]any {
	return map[string]any{"verdict": r.Verdict, "llm_confidence": r.Confidence, "facts_considered": len(facts), "fact_ids": factIDsOf(facts), "cited_fact_ids": cited}
}

// recordUnactedEvidence logs a verdict about a belief that changed neither its
// status nor its confidence. Neutral verdicts are deliberately not logged:
// "nothing relevant came in" is what silence in the log has to keep meaning.
func (b *Brain) recordUnactedEvidence(ctx context.Context, h *models.Hypothesis, r *reasoner.HypothesisEvidenceResult, facts []models.Fact, cited []int64, extra map[string]any) error {
	detail := verdictDetail(r, facts, cited)
	for k, v := range extra {
		detail[k] = v
	}
	return recordHypothesisEvent(ctx, b.pool, hypothesisEvent{
		HypothesisID:   h.ID,
		NamespaceID:    h.NamespaceID,
		Event:          HypothesisEventEvidence,
		StatusFrom:     strPtr(h.Status),
		StatusTo:       h.Status,
		ConfidenceFrom: &h.Confidence,
		ConfidenceTo:   &h.Confidence,
		Reason:         strPtr(r.Reasoning),
		Detail:         detail,
	})
}
