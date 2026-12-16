package brain

import (
	"context"
	"fmt"
	"strings"
)

// NamespaceCounts is what one namespace holds, including everything under it.
type NamespaceCounts struct {
	Episodes   int `json:"episodes"`
	Facts      int `json:"facts"`
	Goals      int `json:"goals"`
	Hypotheses int `json:"hypotheses"`
	Failures   int `json:"failures"`
}

// NamespaceCounts counts per namespace id, rolled up over the tree. Each kind
// uses the filter of its own unfiltered list, so a number here matches the
// total that list reports for the namespace.
func (b *Brain) NamespaceCounts(ctx context.Context) (map[int64]NamespaceCounts, error) {
	rows, err := b.pool.Query(ctx, "SELECT id, slug FROM namespaces")
	if err != nil {
		return nil, fmt.Errorf("namespace counts: %w", err)
	}
	defer rows.Close()

	slugs := map[int64]string{}
	bySlug := map[string]int64{}
	var ids []int64
	for rows.Next() {
		var id int64
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			return nil, fmt.Errorf("namespace counts: scan: %w", err)
		}
		slugs[id], bySlug[slug] = slug, id
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("namespace counts: %w", err)
	}
	rows.Close()

	out := make(map[int64]NamespaceCounts, len(ids))
	for _, id := range ids {
		out[id] = NamespaceCounts{}
	}

	add := func(table, where string, args []any, field func(*NamespaceCounts) *int) error {
		rows, err := b.pool.Query(ctx,
			"SELECT namespace_id, count(*) FROM "+table+" WHERE "+where+" GROUP BY namespace_id", args...)
		if err != nil {
			return fmt.Errorf("namespace counts: %s: %w", table, err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				return fmt.Errorf("namespace counts: scan %s: %w", table, err)
			}
			// The namespace itself and every ancestor that exists, "/" included.
			slug := slugs[id]
			targets := []string{slug}
			for p := slug; p != "/" && p != ""; {
				p = p[:strings.LastIndex(p, "/")]
				if p == "" {
					targets = append(targets, "/")
					break
				}
				targets = append(targets, p)
			}
			for _, t := range targets {
				if target, ok := bySlug[t]; ok {
					c := out[target]
					*field(&c) += n
					out[target] = c
				}
			}
		}
		return rows.Err()
	}

	factsWhere, factsArgs := factWhereWindow(ids, nil, nil, nil, nil, nil, nil, nil)
	goalsWhere, goalsArgs := goalWhere(ids, "", nil)
	hypWhere, hypArgs := hypothesisWhere(ids, "")
	failWhere, failArgs := failureWhere(ids, nil)
	for _, k := range []struct {
		table, where string
		args         []any
		field        func(*NamespaceCounts) *int
	}{
		{"episodes", "namespace_id = ANY($1) AND deleted_at IS NULL", []any{ids}, func(c *NamespaceCounts) *int { return &c.Episodes }},
		{"facts", factsWhere, factsArgs, func(c *NamespaceCounts) *int { return &c.Facts }},
		{"goals", goalsWhere, goalsArgs, func(c *NamespaceCounts) *int { return &c.Goals }},
		{"hypotheses", hypWhere, hypArgs, func(c *NamespaceCounts) *int { return &c.Hypotheses }},
		{"failures", failWhere, failArgs, func(c *NamespaceCounts) *int { return &c.Failures }},
	} {
		if err := add(k.table, k.where, k.args, k.field); err != nil {
			return nil, err
		}
	}
	return out, nil
}
