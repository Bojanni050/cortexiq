package brain

import (
	"context"
	"fmt"
	"time"

	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

// ContradictionEval is what detection would do today with one recorded pair.
type ContradictionEval struct {
	ID          int64   `json:"id"`
	Entity      string  `json:"entity"`
	Property    string  `json:"property"`
	Outcome     string  `json:"outcome"` // "nothing", "supersede" or "ask"
	Confidence  float32 `json:"confidence"`
	Explanation string  `json:"explanation"`
	Older       string  `json:"older"`
	Newer       string  `json:"newer"`
}

// EvalContradictions runs the most recent contradictions that were put to a
// person through the current detection again. Nothing is written.
func (b *Brain) EvalContradictions(ctx context.Context, limit int) ([]ContradictionEval, error) {
	rows, err := b.pool.Query(ctx,
		`SELECT c.id, c.entity, c.property, coalesce(c.old_value, ''), coalesce(c.new_value, ''), o.content, n.content,
		        `+factRecordedAt("o")+`, `+factRecordedAt("n")+`
		 FROM contradictions c
		 JOIN facts o ON o.id = c.old_fact_id
		 JOIN facts n ON n.id = c.new_fact_id
		 WHERE c.method = 'structured'
		 ORDER BY c.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("eval contradictions query: %w", err)
	}
	defer rows.Close()

	type pair struct {
		ContradictionEval
		older, newer reasoner.Statement
	}
	var pairs []pair
	for rows.Next() {
		var p pair
		var oldAt, newAt time.Time
		if err := rows.Scan(&p.ID, &p.Entity, &p.Property, &p.older.Value, &p.newer.Value,
			&p.older.Content, &p.newer.Content, &oldAt, &newAt); err != nil {
			return nil, fmt.Errorf("scan contradiction: %w", err)
		}
		p.older.RecordedAt, p.newer.RecordedAt = oldAt, newAt
		if newAt.Before(oldAt) {
			p.older, p.newer = p.newer, p.older
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("eval contradictions rows: %w", err)
	}

	names := map[contradictionAction]string{outcomeNothing: "nothing", outcomeSupersede: "supersede", outcomeAsk: "ask"}
	out := make([]ContradictionEval, 0, len(pairs))
	for _, p := range pairs {
		cr, err := b.reasoner.ReasonContradiction(ctx, p.Entity, p.Property, p.older, p.newer)
		if err != nil {
			return out, fmt.Errorf("contradiction %d: %w", p.ID, err)
		}
		p.Outcome = names[contradictionOutcome(cr, p.older.RecordedAt, p.newer.RecordedAt)]
		p.Confidence, p.Explanation = cr.Confidence, cr.Explanation
		p.Older, p.Newer = p.older.Content, p.newer.Content
		out = append(out, p.ContradictionEval)
	}
	return out, nil
}
