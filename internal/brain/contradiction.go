// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
	"github.com/jackc/pgx/v5"
)

var ErrContradictionNotFound = fmt.Errorf("brain: contradiction not found")

// DetectContradictions checks a newly inserted fact against existing facts
// with the same (entity, property) in the same namespace. "Same" ignores capitals
// and surrounding spaces: the extractor quotes names as it finds them, so
// "CortexIQ" and "cortexiq" arrive as two spellings of one entity, and an exact
// match let two facts about it contradict each other unnoticed. The stored
// spelling is left alone; only the lookup folds it (index facts_entity_property_ci).
// Returns the number of contradictions detected and auto-resolved.
func (b *Brain) DetectContradictions(ctx context.Context, nsID int64, fact *models.Fact) (detected, autoResolved int, err error) {
	if fact.Entity == nil || fact.Property == nil || strings.TrimSpace(*fact.Entity) == "" || strings.TrimSpace(*fact.Property) == "" {
		return 0, 0, nil
	}

	// sim is the cosine similarity of the old fact with the new one, 0 when either
	// has no embedding. It only matters when the same-fact review is on.
	rows, err := b.pool.Query(ctx,
		`SELECT f.id, f.content, f.value, f.confidence,
		        CASE WHEN f.embedding IS NULL OR n.embedding IS NULL THEN 0
		             ELSE 1 - (f.embedding <=> n.embedding) END,
		        coalesce(n.content, ''),
		        `+factRecordedAt("f")+`,
		        coalesce(`+factRecordedAt("n")+`, now())
		 FROM facts f LEFT JOIN facts n ON n.id = $4
		 WHERE f.namespace_id = $1
		   AND f.entity IS NOT NULL AND f.property IS NOT NULL
		   AND lower(btrim(f.entity)) = lower(btrim($2)) AND lower(btrim(f.property)) = lower(btrim($3))
		   AND f.id != $4 AND f.deleted_at IS NULL AND f.valid_until IS NULL`,
		nsID, *fact.Entity, *fact.Property, fact.ID,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("detect contradictions query: %w", err)
	}
	defer rows.Close()

	type existingFact struct {
		ID         int64
		Content    string
		Value      *string
		Confidence float32
		Sim        float64
		NewContent string
		At         time.Time
		NewAt      time.Time
	}

	var existing []existingFact
	for rows.Next() {
		var ef existingFact
		if err := rows.Scan(&ef.ID, &ef.Content, &ef.Value, &ef.Confidence, &ef.Sim, &ef.NewContent, &ef.At, &ef.NewAt); err != nil {
			return 0, 0, fmt.Errorf("scan existing fact: %w", err)
		}
		existing = append(existing, ef)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("existing facts rows: %w", err)
	}

	newValue := ""
	if fact.Value != nil {
		newValue = *fact.Value
	}

	for _, ef := range existing {
		oldValue := ""
		if ef.Value != nil {
			oldValue = *ef.Value
		}

		if oldValue == newValue {
			continue
		}

		// Two facts about one entity and property that say the same thing in other
		// words are not in conflict, and expiring the older one would drop a true
		// claim (a reworded core preference expired that way). Close facts get the
		// same review dedup uses; if it says "same", neither supersede nor record.
		// A failed review falls through to the normal check, as before.
		newContent := fact.Content
		if newContent == "" {
			newContent = ef.NewContent
		}
		if contradictionReviewDue(ef.Sim, b.config.ContradictionReviewThreshold) && newContent != "" {
			if same, sameErr := b.reasoner.ReasonSameFact(ctx, ef.Content, newContent); sameErr == nil && same {
				continue
			}
		}

		// Order the two by when they were recorded, not by which was consolidated
		// last: an old conversation processed late must not expire newer news.
		older := contradictionSide{ef.ID, reasoner.Statement{Value: oldValue, Content: ef.Content, RecordedAt: ef.At}}
		newer := contradictionSide{fact.ID, reasoner.Statement{Value: newValue, Content: newContent, RecordedAt: ef.NewAt}}
		if newer.RecordedAt.Before(older.RecordedAt) {
			older, newer = newer, older
		}

		cr, llmErr := b.reasoner.ReasonContradiction(ctx, *fact.Entity, *fact.Property, older.Statement, newer.Statement)
		if llmErr != nil {
			continue
		}

		detected++

		switch contradictionOutcome(cr, older.RecordedAt, newer.RecordedAt) {
		case outcomeSupersede:
			autoResolved++
			if err := b.autoSupersede(ctx, nsID, older.id, newer.id, *fact.Entity, *fact.Property, older.Value, newer.Value, cr.Confidence); err != nil {
				continue
			}
			// The incoming fact was the older one and has ended; nothing is left to
			// compare it with.
			if older.id == fact.ID {
				return detected, autoResolved, nil
			}

		case outcomeAsk:
			if err := b.recordContradiction(ctx, nsID, older.id, newer.id, *fact.Entity, *fact.Property, older.Value, newer.Value, cr.Confidence, "structured"); err != nil {
				continue
			}
		}
	}

	return detected, autoResolved, nil
}

type contradictionSide struct {
	id int64
	reasoner.Statement
}

// factRecordedAt is the SQL for when a fact's statement was made: the latest of
// the episodes it rests on, or the fact's own creation without any.
func factRecordedAt(alias string) string {
	return `coalesce((SELECT max(e.occurred_at) FROM fact_sources s JOIN episodes e ON e.id = s.episode_id WHERE s.fact_id = ` + alias + `.id), ` + alias + `.created_at)`
}

type contradictionAction int

const (
	outcomeNothing contradictionAction = iota
	outcomeSupersede
	outcomeAsk
)

// A person is only asked when neither the model nor the dates can settle it.
const (
	supersedeConfidence      = 0.9
	supersedeNewerConfidence = 0.7
)

func contradictionOutcome(cr *reasoner.ContradictionResult, older, newer time.Time) contradictionAction {
	switch cr.Classification {
	case reasoner.ClassificationReplacement:
		if cr.Confidence >= supersedeConfidence || (cr.Confidence >= supersedeNewerConfidence && newer.After(older)) {
			return outcomeSupersede
		}
		return outcomeAsk
	case reasoner.ClassificationContradiction:
		return outcomeAsk
	}
	return outcomeNothing
}

// contradictionReviewDue says whether two facts are close enough to be asked about
// as a rewording. A threshold of 0 (or below) switches the review off.
func contradictionReviewDue(sim, threshold float64) bool {
	return threshold > 0 && sim >= threshold
}

func (b *Brain) autoSupersede(ctx context.Context, nsID, oldFactID, newFactID int64, entity, property, oldValue, newValue string, confidence float32) error {
	now := time.Now().UTC()

	_, err := b.pool.Exec(ctx,
		"UPDATE facts SET valid_until = $2, known_until = $2, updated_at = $3 WHERE id = $1",
		oldFactID, now, now,
	)
	if err != nil {
		return fmt.Errorf("supersede old fact: %w", err)
	}

	resolution := "superseded"
	_, err = b.pool.Exec(ctx,
		`INSERT INTO contradictions (namespace_id, old_fact_id, new_fact_id, entity, property, old_value, new_value, confidence, method, resolved, resolution, resolved_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'auto', TRUE, $9, $10)`,
		nsID, oldFactID, newFactID, entity, property, oldValue, newValue, confidence, resolution, now,
	)
	if err != nil {
		return fmt.Errorf("insert auto-supersede contradiction: %w", err)
	}

	return nil
}

func (b *Brain) recordContradiction(ctx context.Context, nsID, oldFactID, newFactID int64, entity, property, oldValue, newValue string, confidence float32, method string) error {
	_, err := b.pool.Exec(ctx,
		`INSERT INTO contradictions (namespace_id, old_fact_id, new_fact_id, entity, property, old_value, new_value, confidence, method)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		nsID, oldFactID, newFactID, entity, property, oldValue, newValue, confidence, method,
	)
	if err != nil {
		return fmt.Errorf("insert contradiction: %w", err)
	}
	return nil
}

// contradictionWhere builds the filter ListContradictions and CountContradictions
// share: "open" shows unresolved ones, "resolved" only resolved ones, anything
// else shows both.
func contradictionWhere(nsIDs []int64, status string) (string, []any) {
	where := "namespace_id = ANY($1)"
	args := []any{nsIDs}
	switch status {
	case "open":
		where += " AND resolved = FALSE"
	case "resolved":
		where += " AND resolved = TRUE"
	}
	return where, args
}

// CountContradictions counts the contradictions ListContradictions would
// return for the same status filter, ignoring paging.
func (b *Brain) CountContradictions(ctx context.Context, namespaceSlugs []string, status string) (int, error) {
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return 0, err
	}
	where, args := contradictionWhere(nsIDs, status)
	return b.countWhere(ctx, "contradictions", where, args...)
}

// ListContradictions returns contradictions for namespaces matching the given
// paths, filtered by status ("open", "resolved" or both when empty).
func (b *Brain) ListContradictions(ctx context.Context, namespaceSlugs []string, status string, page Pagination) ([]models.Contradiction, error) {
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}

	page = page.Sanitize()

	where, args := contradictionWhere(nsIDs, status)
	query := `SELECT id, namespace_id, old_fact_id, new_fact_id, entity, property, old_value, new_value,
		 confidence, method, resolved, resolution, resolved_at, created_at
		 FROM contradictions WHERE ` + where +
		fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, page.Limit, page.Offset)
	rows, err := b.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list contradictions: %w", err)
	}
	defer rows.Close()

	var result []models.Contradiction
	for rows.Next() {
		var c models.Contradiction
		if err := rows.Scan(
			&c.ID, &c.NamespaceID, &c.OldFactID, &c.NewFactID,
			&c.Entity, &c.Property, &c.OldValue, &c.NewValue,
			&c.Confidence, &c.Method, &c.Resolved, &c.Resolution,
			&c.ResolvedAt, &c.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan contradiction: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := b.attachContradictionFacts(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

// attachContradictionFacts fills in the text of both sides. The dashboard used
// to resolve these from a paged fact list, which silently broke the moment a
// namespace passed that page size: a live fact then read as "not available".
func (b *Brain) attachContradictionFacts(ctx context.Context, items []models.Contradiction) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items)*2)
	for _, c := range items {
		if c.OldFactID > 0 {
			ids = append(ids, c.OldFactID)
		}
		if c.NewFactID > 0 {
			ids = append(ids, c.NewFactID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := b.pool.Query(ctx, `SELECT id, content FROM facts WHERE id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("attach contradiction facts: %w", err)
	}
	byID := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var content string
		if err := rows.Scan(&id, &content); err != nil {
			rows.Close()
			return fmt.Errorf("attach contradiction facts: %w", err)
		}
		byID[id] = content
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("attach contradiction facts: %w", err)
	}
	for i := range items {
		items[i].OldFactContent = byID[items[i].OldFactID]
		items[i].NewFactContent = byID[items[i].NewFactID]
	}
	return nil
}

// ErrResolutionRequired rejects a resolve without a note: a resolution that
// does not say why is a verdict nobody can check later.
var ErrResolutionRequired = fmt.Errorf("brain: a resolution note is required")

// ResolveContradiction marks a contradiction as resolved with the given
// resolution. An empty note is refused, so a stray click can never make a
// contradiction disappear silently.
func (b *Brain) ResolveContradiction(ctx context.Context, id int64, resolution string) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(resolution) == "" {
		return ErrResolutionRequired
	}
	now := time.Now().UTC()

	tag, err := b.pool.Exec(ctx,
		`UPDATE contradictions SET resolved = TRUE, resolution = $2, resolved_at = $3 WHERE id = $1`,
		id, resolution, now,
	)
	if err != nil {
		return fmt.Errorf("resolve contradiction: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrContradictionNotFound
	}
	return nil
}

// UnresolveContradiction reopens a resolved contradiction. The resolution note
// is kept: it says why it was resolved, which is exactly what you want to read
// before deciding that it should not have been.
func (b *Brain) UnresolveContradiction(ctx context.Context, id int64) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	tag, err := b.pool.Exec(ctx,
		`UPDATE contradictions SET resolved = FALSE, resolved_at = NULL WHERE id = $1`,
		id,
	)
	if err != nil {
		return fmt.Errorf("unresolve contradiction: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrContradictionNotFound
	}
	return nil
}

// GetContradiction returns a single contradiction by ID.
func (b *Brain) GetContradiction(ctx context.Context, id int64) (*models.Contradiction, error) {
	var c models.Contradiction
	err := b.pool.QueryRow(ctx,
		`SELECT id, namespace_id, old_fact_id, new_fact_id, entity, property, old_value, new_value,
		 confidence, method, resolved, resolution, resolved_at, created_at
		 FROM contradictions WHERE id = $1`,
		id,
	).Scan(
		&c.ID, &c.NamespaceID, &c.OldFactID, &c.NewFactID,
		&c.Entity, &c.Property, &c.OldValue, &c.NewValue,
		&c.Confidence, &c.Method, &c.Resolved, &c.Resolution,
		&c.ResolvedAt, &c.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrContradictionNotFound
		}
		return nil, fmt.Errorf("get contradiction: %w", err)
	}
	single := []models.Contradiction{c}
	if err := b.attachContradictionFacts(ctx, single); err != nil {
		return nil, err
	}
	c = single[0]
	return &c, nil
}
