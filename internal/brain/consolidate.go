// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/observability"
)

// ConsolidationResult describes the outcome of a consolidation run.
type ConsolidationResult struct {
	Namespace         string        `json:"namespace"`
	Duration          time.Duration `json:"duration"`
	EpisodesRead      int           `json:"episodes_read"`
	EpisodesSkipped   int           `json:"episodes_skipped"`
	ClustersFound     int           `json:"clusters_found"`
	FactsCreated      int           `json:"facts_created"`
	FactsDeduplicated int           `json:"facts_deduplicated"`
	// FactsRefused counts facts not stored because their value was rejected
	// earlier in the namespace and the rejection stands. A tombstone that fires
	// stores nothing, so without this count it looks like a run that found
	// nothing.
	FactsRefused int `json:"facts_refused"`
	// DedupNearMisses counts facts that were stored as new while a near-twin —
	// a candidate above dedupNearMissFloor — was already there. Duplicates are
	// born in that band and nothing else reports on it.
	DedupNearMisses            int `json:"dedup_near_misses"`
	RelationshipsFound         int `json:"relationships_found"`
	CausalLinksFound           int `json:"causal_links_found"`
	PatternsFound              int `json:"patterns_found"`
	ContradictionsFound        int `json:"contradictions_found"`
	ContradictionsAutoResolved int `json:"contradictions_auto_resolved"`
	GoalsAnnotated             int `json:"goals_annotated"`
	GoalsSuggestedComplete     int `json:"goals_suggested_complete"`
	FailureRepeatsDetected     int `json:"failure_repeats_detected"`
	FailurePatternsFound       int `json:"failure_patterns_found"`
	// HypothesesAutoConfirmed counts hypotheses that became corroborated. The
	// name predates that status and stays so the API does not break.
	HypothesesAutoConfirmed int      `json:"hypotheses_auto_confirmed"`
	HypothesesAutoRejected  int      `json:"hypotheses_auto_rejected"`
	HypothesesUpdated       int      `json:"hypotheses_updated"`
	HypothesesProposed      int      `json:"hypotheses_proposed"`
	FactsDecayed            int      `json:"facts_decayed"`
	FactsExpired            int      `json:"facts_expired"`
	MentalModelsRefreshed   int      `json:"mental_models_refreshed"`
	MentalModelsFailed      int      `json:"mental_models_failed"`
	LLMCalls                int      `json:"llm_calls"`
	LLMCallsLimited         bool     `json:"llm_calls_limited"`
	Errors                  []string `json:"errors,omitempty"`
	// TagFilter is set when the run was scoped to a tag instead of the whole
	// namespace. Such a run only does the episode-to-fact stage and leaves the
	// namespace-wide stages (relationships, patterns, mental models) untouched.
	TagFilter []string `json:"tag_filter,omitempty"`
	// Disabled is set when consolidation.enabled is off here: nothing ran, and
	// the episodes stay unread until it is switched on again.
	Disabled bool `json:"disabled,omitempty"`
}

// Consolidate runs the full 8-stage consolidation pipeline for a namespace.
func (b *Brain) Consolidate(ctx context.Context, namespaceSlug string) (ConsolidationResult, error) {
	return b.ConsolidateWithTags(ctx, namespaceSlug, nil)
}

// ConsolidateWithTags runs consolidation with an optional tag selection. With no
// tags it is exactly the full pipeline. With tags it is a targeted run: only the
// episodes carrying every tag are read, and only the episode-to-fact stage runs.
//
// Two deliberate restrictions. The checkpoint is not advanced, because a tag
// filter leaves gaps and a checkpoint that jumps over them would skip the
// untagged episodes in those gaps forever. The later stages are skipped, because
// they operate on facts and mental models for the whole namespace — running them
// on a partial selection would make their output depend on which tag you happened
// to pick.
func (b *Brain) ConsolidateWithTags(ctx context.Context, namespaceSlug string, tags []string) (ConsolidationResult, error) {
	if err := validatePath(namespaceSlug); err != nil {
		return ConsolidationResult{}, err
	}
	nsID, err := b.resolveNamespaceID(ctx, namespaceSlug)
	if err != nil {
		return ConsolidationResult{}, err
	}
	return b.consolidateByIDWithTags(ctx, nsID, tags)
}

// ConsolidateByIDWithTags is ConsolidateByID with an optional tag selection, for
// callers that already resolved a namespace ID. With no tags it runs the full
// pipeline; with tags it is the targeted run described on ConsolidateWithTags.
func (b *Brain) ConsolidateByIDWithTags(ctx context.Context, nsID int64, tags []string) (ConsolidationResult, error) {
	return b.consolidateByIDWithTags(ctx, nsID, tags)
}

// ConsolidateByID runs the full 8-stage consolidation pipeline for a namespace by ID.
// Stages run in execution order:
// 1. Episodes -> Facts                    (cluster + synthesize, with inline contradiction detection)
// 2. Facts -> Relationships               (extract entity edges)
// 3. Facts -> Causal Links                (cause/effect relationships)
// 4. Goal Progress Inference              (annotate goals from new facts)
// 5. Failure Pattern Detection            (recurring failures across episodes)
// 6. Facts + Relationships -> Patterns    (extract abstractions)
// 7. Hypothesis Evidence Scanning         (auto-confirm/reject pending hypotheses)
// 8. Hypothesis Proposals                 (propose inferred beliefs from new facts)
// 9. Confidence Decay                     (pure-SQL, no LLM)
func (b *Brain) ConsolidateByID(ctx context.Context, nsID int64) (ConsolidationResult, error) {
	return b.consolidateByIDWithTags(ctx, nsID, nil)
}

// consolidateByIDWithTags is ConsolidateByID with an optional tag selection. A
// non-empty tag set turns the run into the scoped form described on
// ConsolidateWithTags.
func (b *Brain) consolidateByIDWithTags(ctx context.Context, nsID int64, tags []string) (ConsolidationResult, error) {
	tagFilter, err := NormalizeTags(tags)
	if err != nil {
		return ConsolidationResult{}, err
	}
	slug, enabled, err := b.consolidationEnabled(ctx, nsID)
	if err != nil {
		return ConsolidationResult{}, err
	}
	if !enabled {
		return ConsolidationResult{Namespace: slug, Disabled: true}, nil
	}
	if len(tagFilter) > 0 {
		return b.consolidateTagScoped(ctx, nsID, tagFilter)
	}
	return b.consolidateNamespace(ctx, nsID)
}

// consolidateTagScoped runs the episode-to-fact stage over the episodes that
// carry every tag and nothing else. It never touches the consolidation
// checkpoint or the namespace-wide stages; see ConsolidateWithTags for why.
func (b *Brain) consolidateTagScoped(ctx context.Context, nsID int64, tags []string) (ConsolidationResult, error) {
	start := time.Now()

	var namespaceSlug string
	_ = b.pool.QueryRow(ctx, "SELECT slug FROM namespaces WHERE id = $1", nsID).Scan(&namespaceSlug)

	nsCfg := b.namespaceRunConfig(ctx, nsID)
	ctx = withLLMBudget(ctx, nsCfg.MaxLLMCallsPerRun)

	result := ConsolidationResult{Namespace: namespaceSlug, TagFilter: tags}

	created, deduped, read, skipped, clustersFound, nearMisses, refused, llmCalls, contFound, contAuto, errs := b.consolidateEpisodesToFacts(ctx, nsID, nil, tags)
	result.FactsCreated = created
	result.FactsDeduplicated = deduped
	result.EpisodesRead = read
	result.EpisodesSkipped = skipped
	result.ClustersFound = clustersFound
	result.DedupNearMisses = nearMisses
	result.FactsRefused = refused
	result.LLMCalls = llmCalls
	result.ContradictionsFound = contFound
	result.ContradictionsAutoResolved = contAuto
	result.Errors = errs
	result.Duration = time.Since(start)
	return result, nil
}

func (b *Brain) consolidateNamespace(ctx context.Context, nsID int64) (ConsolidationResult, error) {
	start := time.Now()

	var namespaceSlug string
	_ = b.pool.QueryRow(ctx, "SELECT slug FROM namespaces WHERE id = $1", nsID).Scan(&namespaceSlug)

	// Per-namespace overrides resolve over the ancestor chain with the global
	// config as the default; a namespace without overrides gets exactly the
	// process configuration.
	nsCfg := b.namespaceRunConfig(ctx, nsID)
	ctx = withLLMBudget(ctx, nsCfg.MaxLLMCallsPerRun)

	result := ConsolidationResult{Namespace: namespaceSlug}

	cp, err := b.GetOrCreateConsolidationProgress(ctx, nsID)
	if err != nil {
		return result, fmt.Errorf("get progress: %w", err)
	}

	// Stage 1: Episodes -> Facts (+ Stage 4: Contradiction detection)
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		factsCreated, factsDeduped, episodesRead, episodesSkipped, clustersFound, nearMisses, refused, llmCalls, contFound, contAuto, errs := b.consolidateEpisodesToFacts(ctx, nsID, cp, nil)
		result.FactsCreated = factsCreated
		result.FactsDeduplicated = factsDeduped
		result.EpisodesRead = episodesRead
		result.EpisodesSkipped = episodesSkipped
		result.ClustersFound = clustersFound
		result.DedupNearMisses = nearMisses
		result.FactsRefused = refused
		result.LLMCalls += llmCalls
		result.ContradictionsFound = contFound
		result.ContradictionsAutoResolved = contAuto
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 2: Facts -> Relationships
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		relCount, llmCalls, errs := b.consolidateFactsToRelationships(ctx, nsID, cp)
		result.RelationshipsFound = relCount
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 3.5: Facts -> Causal Links
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		causalCount, llmCalls, errs := b.consolidateFactsToCausalLinks(ctx, nsID, cp)
		result.CausalLinksFound = causalCount
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 6: Goal Progress Inference
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		annotated, suggestedComplete, llmCalls, errs := b.consolidateGoalProgress(ctx, nsID, cp)
		result.GoalsAnnotated = annotated
		result.GoalsSuggestedComplete = suggestedComplete
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 7: Failure Pattern Detection
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		repeats, patterns, refused, llmCalls, errs := b.consolidateFailurePatterns(ctx, nsID, cp)
		result.FailureRepeatsDetected = repeats
		result.FailurePatternsFound = patterns
		result.FactsRefused += refused
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 3: Facts + Relationships -> Patterns
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		patCount, llmCalls, errs := b.consolidateToPatterns(ctx, nsID, cp)
		result.PatternsFound = patCount
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 3b: Relationship clusters -> Patterns. The window above only sees
	// facts that happen to sit next to each other; recurrence across weeks lives
	// in the graph, where the same relation points at one target from many
	// sources. Its own cursor decides what has already been judged.
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		shapeCount, llmCalls, errs := b.consolidateToShapePatterns(ctx, nsID)
		result.PatternsFound += shapeCount
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 8: Hypothesis Evidence Scanning
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		corroborated, autoRejected, updated, llmCalls, errs := b.consolidateHypothesisEvidence(ctx, nsID, cp)
		result.HypothesesAutoConfirmed = corroborated
		result.HypothesesAutoRejected = autoRejected
		result.HypothesesUpdated = updated
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 8b: Hypothesis Proposals. Runs after evidence scanning so a proposal
	// is not immediately judged against the same facts that suggested it.
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		proposed, llmCalls, errs := b.consolidateHypothesisProposals(ctx, nsID, cp)
		result.HypothesesProposed = proposed
		result.LLMCalls += llmCalls
		result.Errors = append(result.Errors, errs...)
	}

	// Stage 5: Confidence decay
	if ctx.Err() == nil {
		decayResult, err := b.DecayConfidence(ctx, nsID)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("decay confidence: %v", err))
		} else {
			result.FactsDecayed = decayResult.FactsDecayed
			result.FactsExpired = decayResult.FactsExpired
		}
	}

	// Stage 9: refresh mental models whose ground truth changed since their last
	// synthesis. Best effort by design: a model that cannot refresh is recorded
	// on its own row and in the result, but never fails the consolidation.
	if ctx.Err() == nil && !llmBudgetExhausted(ctx) {
		summary, err := b.refreshStaleMentalModels(ctx, nsID)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("refresh mental models: %v", err))
		}
		result.MentalModelsRefreshed = summary.Refreshed
		result.MentalModelsFailed = summary.Failed
		result.Errors = append(result.Errors, summary.Errors...)
	}

	// Save progress
	now := time.Now().UTC()
	cp.LastRun = &now
	saveCtx := ctx
	if ctx.Err() != nil {
		saveCtx = context.Background()
	}
	if err := b.SaveConsolidationProgress(saveCtx, *cp); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("save progress: %v", err))
	}

	result.Duration = time.Since(start)
	if llmBudgetExhausted(ctx) {
		result.LLMCallsLimited = true
	}
	for _, e := range result.Errors {
		if strings.Contains(e, "reasoner call budget exhausted") {
			result.LLMCallsLimited = true
			break
		}
	}

	// Run history is best effort: record a failure so it is visible, but never
	// fail consolidation because history could not be written.
	if err := b.SaveConsolidationRun(saveCtx, nsID, result, start); err != nil {
		result.Errors = append(result.Errors, err.Error())
	}

	observability.RecordConsolidation(observability.Observation{
		Namespace:          namespaceSlug,
		EventsRead:         result.EpisodesRead,
		EventsProcessed:    result.EpisodesRead,
		ClustersFound:      result.ClustersFound,
		FactsCreated:       result.FactsCreated,
		FactsDeduplicated:  result.FactsDeduplicated,
		RelationshipsFound: result.RelationshipsFound,
		LLMCalls:           result.LLMCalls,
		Duration:           result.Duration,
		Errors:             len(result.Errors),
	})

	return result, nil
}
