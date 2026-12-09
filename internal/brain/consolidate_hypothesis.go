// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"log"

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

	if len(hypotheses) == 0 && len(lapsed) == 0 {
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

	candidates, triggers := revivalCandidates(lapsed, facts)
	hypotheses = append(hypotheses, candidates...)

	// With only lapsed beliefs and none of them matching there is nothing to
	// ask, but the cursor still moves so the next run looks at newer facts.
	var results []*reasoner.HypothesisEvidenceResult
	if len(hypotheses) > 0 {
		llmCalls++
		results, err = b.reasoner.ReasonHypothesisEvidence(ctx, hypotheses, facts)
		if err != nil {
			errs = append(errs, fmt.Sprintf("reason hypothesis evidence: %v", err))
			return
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
			if _, statusErr := b.UpdateHypothesisStatus(ctx, r.HypothesisID, "testing"); statusErr != nil {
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
				if err := b.recordUnactedEvidence(ctx, hyp, r, facts, map[string]any{"blocked_by_counterpart": true}); err != nil {
					errs = append(errs, fmt.Sprintf("record evidence for hypothesis %d: %v", r.HypothesisID, err))
				}
				continue
			}
			if err := b.corroborateHypothesis(ctx, hyp, r.NewConfidence, factIDsOf(facts), r.Reasoning); err != nil {
				errs = append(errs, fmt.Sprintf("corroborate hypothesis %d: %v", r.HypothesisID, err))
				continue
			}
			corroborated++

		case r.Verdict == "contradicts" && r.Confidence >= b.config.HypothesisAutoRejectThreshold:
			reason := r.Reasoning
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
			if err := b.recordUnactedEvidence(ctx, hyp, r, facts, nil); err != nil {
				errs = append(errs, fmt.Sprintf("record evidence for hypothesis %d: %v", r.HypothesisID, err))
			}

		case r.Verdict == "supports" || r.Verdict == "weakens":
			_, err := b.pool.Exec(ctx,
				`UPDATE hypotheses SET confidence = $2, updated_at = now() WHERE id = $1`,
				r.HypothesisID, r.NewConfidence,
			)
			if err != nil {
				errs = append(errs, fmt.Sprintf("update hypothesis %d confidence: %v", r.HypothesisID, err))
				continue
			}
			// Only a supporting batch adds to the proof count. A weakening batch
			// is evidence too, but counting it as support would make a belief
			// look better the more it was doubted.
			factIDs := factIDsOf(facts)
			if r.Verdict == "supports" && len(factIDs) > 0 {
				if _, err := b.pool.Exec(ctx,
					`UPDATE hypotheses
					    SET supported_by = ARRAY(SELECT DISTINCT unnest(supported_by || $2::bigint[]))
					  WHERE id = $1`,
					r.HypothesisID, factIDs,
				); err != nil {
					errs = append(errs, fmt.Sprintf("update hypothesis %d support: %v", r.HypothesisID, err))
					continue
				}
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
				Detail:         map[string]any{"verdict": r.Verdict, "llm_confidence": r.Confidence, "facts_considered": len(facts), "fact_ids": factIDs},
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

// recordUnactedEvidence logs a verdict about a belief that changed neither its
// status nor its confidence. Neutral verdicts are deliberately not logged:
// "nothing relevant came in" is what silence in the log has to keep meaning.
func (b *Brain) recordUnactedEvidence(ctx context.Context, h *models.Hypothesis, r *reasoner.HypothesisEvidenceResult, facts []models.Fact, extra map[string]any) error {
	detail := map[string]any{"verdict": r.Verdict, "llm_confidence": r.Confidence, "facts_considered": len(facts), "fact_ids": factIDsOf(facts)}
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
