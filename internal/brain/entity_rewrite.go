package brain

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// entityRewrite counts what a rewrite of entity spellings touched.
type entityRewrite struct {
	Facts      int
	Relations  int
	Duplicates int
	SelfLoops  int
}

// rewriteEntitySpellings points every fact and both ends of every relation that carry
// one of keys at target, then removes what the rewrite made meaningless: a relation
// from target to itself, and relations that became identical (the most confident one
// stays). Matching ignores capitals and surrounding spaces, like the rest of the entity
// code; keys must already be lower-cased spellings. Fact texts, embeddings and history
// rows such as contradictions are left as they were.
//
// It runs inside the caller's transaction, so a dry run is a rollback and the counts
// are exactly what the real run would do.
func rewriteEntitySpellings(ctx context.Context, tx pgx.Tx, nsIDs []int64, target string, keys []string) (entityRewrite, error) {
	var rep entityRewrite

	tag, err := tx.Exec(ctx,
		`UPDATE facts SET entity = $3
		  WHERE namespace_id = ANY($1) AND deleted_at IS NULL AND entity IS NOT NULL
		    AND lower(btrim(entity)) = ANY($2) AND entity <> $3`, nsIDs, keys, target)
	if err != nil {
		return rep, fmt.Errorf("rewrite fact entities: %w", err)
	}
	rep.Facts = int(tag.RowsAffected())

	for _, column := range []string{"from_entity", "to_entity"} {
		tag, err := tx.Exec(ctx,
			`UPDATE relationships SET `+column+` = $3
			  WHERE namespace_id = ANY($1) AND deleted_at IS NULL
			    AND lower(btrim(`+column+`)) = ANY($2) AND `+column+` <> $3`, nsIDs, keys, target)
		if err != nil {
			return rep, fmt.Errorf("rewrite relation entities: %w", err)
		}
		rep.Relations += int(tag.RowsAffected())
	}

	targetKey := entityKey(target)

	// A relation between two spellings of one thing is now a relation from the thing to
	// itself, which says nothing.
	tag, err = tx.Exec(ctx,
		`UPDATE relationships SET deleted_at = now()
		  WHERE namespace_id = ANY($1) AND deleted_at IS NULL
		    AND lower(btrim(from_entity)) = $2 AND lower(btrim(to_entity)) = $2`, nsIDs, targetKey)
	if err != nil {
		return rep, fmt.Errorf("rewrite self loops: %w", err)
	}
	rep.SelfLoops = int(tag.RowsAffected())

	// Only rows that touch the target can have become duplicates, so the rest of the
	// graph is not looked at.
	tag, err = tx.Exec(ctx,
		`WITH ranked AS (
		   SELECT id, row_number() OVER (
		     PARTITION BY namespace_id, lower(btrim(from_entity)), lower(btrim(to_entity)),
		                  COALESCE(canonical_type, lower(btrim(relation_type)))
		     ORDER BY confidence DESC, id) AS rn
		   FROM relationships
		   WHERE namespace_id = ANY($1) AND deleted_at IS NULL
		     AND (lower(btrim(from_entity)) = $2 OR lower(btrim(to_entity)) = $2)
		 )
		 UPDATE relationships r SET deleted_at = now()
		 FROM ranked WHERE r.id = ranked.id AND ranked.rn > 1`, nsIDs, targetKey)
	if err != nil {
		return rep, fmt.Errorf("rewrite duplicate relations: %w", err)
	}
	rep.Duplicates = int(tag.RowsAffected())

	return rep, nil
}
