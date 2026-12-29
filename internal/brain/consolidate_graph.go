// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
	"github.com/jackc/pgx/v5"
)

func (b *Brain) noteRelationshipFailure(nsID, factID int64) int {
	b.relFailMu.Lock()
	defer b.relFailMu.Unlock()
	if b.relFails == nil {
		b.relFails = make(map[relBatchKey]int)
	}
	key := relBatchKey{nsID: nsID, factID: factID}
	b.relFails[key]++
	return b.relFails[key]
}

// clearRelationshipFailure forgets a batch that was read, so a later failure
// starts counting from zero.
func (b *Brain) clearRelationshipFailure(nsID, factID int64) {
	b.relFailMu.Lock()
	defer b.relFailMu.Unlock()
	delete(b.relFails, relBatchKey{nsID: nsID, factID: factID})
}

// pruneRelationshipFailures drops counts for this namespace that no longer point
// at the leading batch. They can never be reached again: the checkpoint only
// moves forward, and facts behind it are not handed to the model in this order.
func (b *Brain) pruneRelationshipFailures(nsID, leading int64) {
	b.relFailMu.Lock()
	defer b.relFailMu.Unlock()
	for key := range b.relFails {
		if key.nsID == nsID && key.factID != leading {
			delete(b.relFails, key)
		}
	}
}

func (b *Brain) consolidateFactsToRelationships(ctx context.Context, nsID int64, cp *models.ConsolidationProgress) (count, llmCalls int, errs []string) {
	sql, args, err := b.queries.FetchFacts(nsID, cp.LastFactID, 50)
	if err != nil {
		errs = append(errs, fmt.Sprintf("build fetch facts: %v", err))
		return
	}

	rows, err := b.pool.Query(ctx, sql, args...)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch facts: %v", err))
		return
	}
	defer rows.Close()

	var facts []models.Fact
	for rows.Next() {
		var f models.Fact
		if err := rows.Scan(&f.ID, &f.NamespaceID, &f.Content, &f.Embedding, &f.EmbeddingModel, &f.Confidence, &f.Entity, &f.Property, &f.Value, &f.ValidFrom, &f.ValidUntil, &f.CreatedAt, &f.UpdatedAt); err != nil {
			errs = append(errs, fmt.Sprintf("scan fact: %v", err))
			continue
		}
		facts = append(facts, f)
	}
	if err := rows.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("fact rows: %v", err))
		return
	}

	if len(facts) == 0 {
		return
	}

	batchSize := b.config.RelationshipBatchSize
	if batchSize <= 0 {
		batchSize = defaultRelationshipBatchSize
	}
	b.pruneRelationshipFailures(nsID, facts[0].ID)

	// One LLM call per batch of facts instead of per fact. Facts are done per
	// batch; the checkpoint only moves over a contiguous run of done facts so a
	// failed batch is retried next run without blocking the ones before it.
	done := make(map[int64]bool)
	for start := 0; start < len(facts); start += batchSize {
		if ctx.Err() != nil {
			break
		}
		end := start + batchSize
		if end > len(facts) {
			end = len(facts)
		}
		batch := facts[start:end]

		byFact, err := b.reasoner.ReasonRelationshipsBatch(ctx, batch)
		llmCalls++
		if err != nil {
			// An answer that cannot be read used to block the checkpoint for the
			// whole namespace: every fact behind it waited until someone changed
			// the code. Such a batch is written off after a few runs so the stage
			// can move on, and the facts are named in the run's errors so the gap
			// stays visible. A provider that could not be reached is not written
			// off: that says nothing about this batch and may pass next run.
			if reasoner.IsAnswerError(err) && b.noteRelationshipFailure(nsID, batch[0].ID) >= relationshipBatchGivesUp {
				log.Printf("relationships: namespace %d: giving up on facts %d-%d after %d unreadable answers: %v",
					nsID, batch[0].ID, batch[len(batch)-1].ID, relationshipBatchGivesUp, err)
				errs = append(errs, fmt.Sprintf("relationships skipped facts %d-%d after %d unreadable answers (they keep no relationships): %v",
					batch[0].ID, batch[len(batch)-1].ID, relationshipBatchGivesUp, err))
				for _, f := range batch {
					done[f.ID] = true
				}
				b.clearRelationshipFailure(nsID, batch[0].ID)
				continue
			}
			errs = append(errs, fmt.Sprintf("reason relationships facts %d-%d: %v", batch[0].ID, batch[len(batch)-1].ID, err))
			continue
		}
		b.clearRelationshipFailure(nsID, batch[0].ID)

		batchOK := true
		for _, fact := range batch {
			for _, rel := range byFact[fact.ID] {
				if rel.FromEntity == "" || rel.RelationType == "" || rel.ToEntity == "" {
					continue
				}

				created, err := b.storeRelationship(ctx, nsID, fact.ID, rel)
				if err != nil {
					errs = append(errs, fmt.Sprintf("store relationship: %v", err))
					batchOK = false
					continue
				}
				if created {
					count++
				}
			}
		}
		if batchOK {
			for _, f := range batch {
				done[f.ID] = true
			}
		}
	}

	ids := make([]int64, len(facts))
	for i, f := range facts {
		ids[i] = f.ID
	}
	cp.LastFactID = contiguousCheckpoint(ids, done, cp.LastFactID)
	return
}

// storeRelationship inserts an extracted relationship unless the same statement is
// already stored. "The same" ignores which fact it was extracted from, the case of
// the entities and, via canonical_type, the exact wording of the relation
// ("includes" vs "contains"): the same edge stated by several facts used to be
// stored once per fact (e.g. "Bo uses Kilo Code" six times). A repeat only raises
// the stored confidence; source_fact_id keeps pointing at the first fact. Returns
// whether a new row was created.
func (b *Brain) storeRelationship(ctx context.Context, nsID, factID int64, rel *reasoner.StructuredRelationship) (bool, error) {
	// Folding happens here, once, for every writer: the extractor may only quote a
	// name verbatim ("from and to must be mentioned verbatim in that fact"), so the
	// same product arrives as "Hindsight", "the Hindsight MCP setup" and
	// "Hindsight's MCP server" from three facts. Storing them as three entities
	// inflated the source count the sweep thresholds on.
	from, fromOK := NormalizeEntity(rel.FromEntity)
	to, toOK := NormalizeEntity(rel.ToEntity)
	if !fromOK || !toOK {
		// "the problem --affects--> the workload" names nothing. Dropping it keeps
		// the graph honest; the fact itself is still there to be recalled.
		return false, nil
	}
	from, err := resolveEntityAlias(ctx, b.pool, nsID, from)
	if err != nil {
		return false, err
	}
	to, err = resolveEntityAlias(ctx, b.pool, nsID, to)
	if err != nil {
		return false, err
	}
	// Fold the alias target too, so an alias written with capitals stores the
	// same spelling as every other writer (see foldEntityCase).
	from = foldEntityCase(from)
	to = foldEntityCase(to)
	// Two names for one thing make a relation from the thing to itself.
	if entityKey(from) == entityKey(to) {
		return false, nil
	}
	// A model that has nothing to say sometimes answers with the word for it. A
	// relation whose type is "null" says nothing either, and it would sit in the
	// graph as a real edge.
	if IsPlaceholderRelationType(rel.RelationType) {
		return false, nil
	}

	// Rows without a canonical_type are compared by their normalised
	// relation_type: "pushed to" and "pushed_to" are one predicate, and three
	// different normalisations in this codebase is two too many.
	key := rel.CanonicalType
	if key == "" {
		key = reasoner.NormalizeRelationType(rel.RelationType)
	}

	var id int64
	var conf float32
	err = b.pool.QueryRow(ctx,
		`SELECT id, confidence FROM relationships
		 WHERE namespace_id = $1 AND lower(from_entity) = lower($2) AND lower(to_entity) = lower($3)
		   AND COALESCE(canonical_type, lower(regexp_replace(btrim(relation_type), '[[:space:]-]+', '_', 'g'))) = $4
		   AND deleted_at IS NULL
		 ORDER BY id LIMIT 1`,
		nsID, from, to, key,
	).Scan(&id, &conf)
	switch {
	case err == nil:
		if rel.Confidence > conf {
			if _, err := b.pool.Exec(ctx, "UPDATE relationships SET confidence = $2 WHERE id = $1", id, rel.Confidence); err != nil {
				return false, fmt.Errorf("raise relationship confidence: %w", err)
			}
		}
		return false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return false, fmt.Errorf("look up relationship: %w", err)
	}

	if _, err := b.pool.Exec(ctx,
		`INSERT INTO relationships (namespace_id, from_entity, relation_type, canonical_type, to_entity, confidence, source_fact_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		nsID, from, rel.RelationType, strPtrOrNull(rel.CanonicalType), to, rel.Confidence, factID,
	); err != nil {
		return false, fmt.Errorf("insert relationship: %w", err)
	}
	return true, nil
}

// --- Stage 3.5: Facts -> Causal Links ---

func (b *Brain) consolidateFactsToCausalLinks(ctx context.Context, nsID int64, cp *models.ConsolidationProgress) (count, llmCalls int, errs []string) {
	sql, args, err := b.queries.FetchFacts(nsID, cp.LastCausalFactID, 30)
	if err != nil {
		errs = append(errs, fmt.Sprintf("build fetch facts for causal: %v", err))
		return
	}

	rows, err := b.pool.Query(ctx, sql, args...)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch facts for causal: %v", err))
		return
	}
	defer rows.Close()

	var facts []models.Fact
	for rows.Next() {
		var f models.Fact
		if err := rows.Scan(&f.ID, &f.NamespaceID, &f.Content, &f.Embedding, &f.EmbeddingModel, &f.Confidence, &f.Entity, &f.Property, &f.Value, &f.ValidFrom, &f.ValidUntil, &f.CreatedAt, &f.UpdatedAt); err != nil {
			errs = append(errs, fmt.Sprintf("scan fact for causal: %v", err))
			continue
		}
		facts = append(facts, f)
	}
	if err := rows.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("fact rows for causal: %v", err))
		return
	}

	if len(facts) < 2 {
		return
	}

	llmCalls++
	found, detectErrs := b.DetectCausalLinks(ctx, nsID, facts)
	count = found
	errs = append(errs, detectErrs...)

	// Own checkpoint: sharing LastFactID with the relationships stage meant that
	// stage had already advanced it, so this stage saw (almost) no new facts.
	if len(detectErrs) == 0 {
		for _, f := range facts {
			if f.ID > cp.LastCausalFactID {
				cp.LastCausalFactID = f.ID
			}
		}
	}
	return
}

// --- Stage 3: Facts + Relationships -> Patterns ---

func (b *Brain) consolidateToPatterns(ctx context.Context, nsID int64, cp *models.ConsolidationProgress) (count, llmCalls int, errs []string) {
	// Fetch new facts since last pattern extraction
	factSQL, factArgs, err := b.queries.FetchFacts(nsID, cp.LastPatternFactID, 30)
	if err != nil {
		errs = append(errs, fmt.Sprintf("build fetch facts for patterns: %v", err))
		return
	}

	factRows, err := b.pool.Query(ctx, factSQL, factArgs...)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch facts for patterns: %v", err))
		return
	}
	defer factRows.Close()

	var facts []models.Fact
	for factRows.Next() {
		var f models.Fact
		if err := factRows.Scan(&f.ID, &f.NamespaceID, &f.Content, &f.Embedding, &f.EmbeddingModel, &f.Confidence, &f.Entity, &f.Property, &f.Value, &f.ValidFrom, &f.ValidUntil, &f.CreatedAt, &f.UpdatedAt); err != nil {
			errs = append(errs, fmt.Sprintf("scan fact for pattern: %v", err))
			continue
		}
		facts = append(facts, f)
	}
	if err := factRows.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("fact rows for patterns: %v", err))
		return
	}

	if len(facts) == 0 {
		return
	}

	// Fetch new relationships since last pattern extraction
	relSQL, relArgs, err := b.queries.FetchRelationships(nsID, cp.LastPatternRelID, 50)
	if err != nil {
		errs = append(errs, fmt.Sprintf("build fetch rels for patterns: %v", err))
		return
	}

	relRows, err := b.pool.Query(ctx, relSQL, relArgs...)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch rels for patterns: %v", err))
		return
	}
	defer relRows.Close()

	var rels []models.Relationship
	for relRows.Next() {
		var r models.Relationship
		if err := relRows.Scan(&r.ID, &r.NamespaceID, &r.FromEntity, &r.RelationType, &r.ToEntity, &r.Confidence, &r.SourceFactID, &r.CreatedAt); err != nil {
			errs = append(errs, fmt.Sprintf("scan rel for pattern: %v", err))
			continue
		}
		rels = append(rels, r)
	}
	if err := relRows.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("rel rows for patterns: %v", err))
	}

	// A pattern is a regularity across facts AND relationships. With fewer than
	// two facts there is nothing to generalise, and without a relationship the
	// model can only restate a single fact as if it were an insight — which is
	// what filled one namespace with 1260 copies of 200 sentences. Both are
	// needed before asking, so the call is not spent and the checkpoint moves.
	if len(rels) == 0 || len(facts) < 2 {
		b.updatePatternCheckpoint(ctx, cp, facts, rels, len(errs) == 0)
		return
	}

	// Call reasoner for pattern extraction
	mission := b.namespaceRunConfig(ctx, nsID).patternMission
	patterns, err := b.reasoner.ReasonPatterns(reasoner.WithMission(ctx, mission), facts, rels)
	llmCalls++
	if err != nil {
		errs = append(errs, fmt.Sprintf("reason patterns: %v", err))
		// Don't update checkpoint on error
		return
	}

	for _, p := range patterns {
		if p.Content == "" {
			continue
		}

		// Confidence = min(source confidences) * coherence_score
		confidence := p.CoherenceScore
		if len(p.SourceFactIDs) > 0 || len(p.SourceRelIDs) > 0 {
			minConf := float32(1.0)
			for _, fid := range p.SourceFactIDs {
				for _, f := range facts {
					if f.ID == fid && f.Confidence < minConf {
						minConf = f.Confidence
					}
				}
			}
			for _, rid := range p.SourceRelIDs {
				for _, r := range rels {
					if r.ID == rid && r.Confidence < minConf {
						minConf = r.Confidence
					}
				}
			}
			confidence = minConf * p.CoherenceScore
		}

		// If no source IDs provided, use all facts/rels as sources
		sourceFactIDs := p.SourceFactIDs
		sourceRelIDs := p.SourceRelIDs
		if len(sourceFactIDs) == 0 && len(sourceRelIDs) == 0 {
			sourceFactIDs = make([]int64, len(facts))
			for i, f := range facts {
				sourceFactIDs[i] = f.ID
			}
			sourceRelIDs = make([]int64, len(rels))
			for i, r := range rels {
				sourceRelIDs[i] = r.ID
			}
		}

		// A NOT NULL array column takes an empty array, not NULL: a pattern that
		// came with facts but no relations (or the other way round) would
		// otherwise reach the database as a nil slice, which pgx sends as NULL.
		sourceFactIDs = nonNilIDs(sourceFactIDs)
		sourceRelIDs = nonNilIDs(sourceRelIDs)

		// The same rule the stage gate uses, now per pattern: a statement that
		// rests on one fact, or on facts without a relationship between them, is
		// a paraphrase of what we already store.
		if len(sourceFactIDs) < 2 || len(sourceRelIDs) < 1 {
			continue
		}

		if _, err := b.storePattern(ctx, nsID, p.Content, confidence, sourceFactIDs, sourceRelIDs, nil, p.CoherenceScore); err != nil {
			errs = append(errs, fmt.Sprintf("insert pattern: %v", err))
			continue
		}
		count++
	}

	// Only update checkpoint if no errors occurred (bullet-proof: prevents losing patterns)
	b.updatePatternCheckpoint(ctx, cp, facts, rels, len(errs) == 0)
	return
}

func (b *Brain) updatePatternCheckpoint(ctx context.Context, cp *models.ConsolidationProgress, facts []models.Fact, rels []models.Relationship, success bool) {
	// Only advance checkpoint if no errors occurred
	if !success {
		return
	}
	for _, f := range facts {
		if f.ID > cp.LastPatternFactID {
			cp.LastPatternFactID = f.ID
		}
	}
	for _, r := range rels {
		if r.ID > cp.LastPatternRelID {
			cp.LastPatternRelID = r.ID
		}
	}
}
