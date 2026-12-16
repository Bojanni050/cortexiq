package account

// What the administrator sees of everyone: who has an account and which
// memoryspaces exist, with counts only. Nothing stored in a memoryspace is read.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Customer is one account with what it owns and uses.
type Customer struct {
	Account
	Usage
	// Tokens counts the API tokens that still work.
	Tokens int
	Spaces []SpaceInfo
}

// SpaceInfo is one registered memoryspace, without its contents.
type SpaceInfo struct {
	Name string
	// Label is empty when no account owns the memoryspace.
	Label string
	// Memories is the count at the last write.
	Memories int64
	// Host is empty when the database is on the server of the main one.
	Host      string
	CreatedAt time.Time
}

// Overview lists every account, disabled ones included, oldest first, and the
// registered memoryspaces that belong to no account. The default memoryspace has
// no registration and is in neither.
func (s *Store) Overview(ctx context.Context) ([]Customer, []SpaceInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.email, a.memoryspace, a.created_at, a.disabled_at, a.unlimited, a.admin,
			coalesce((SELECT sum(calls) FROM account_llm_usage u
				WHERE u.account_id = a.id AND u.day = (now() AT TIME ZONE 'utc')::date), 0),
			(SELECT count(*) FROM api_tokens t WHERE t.account_id = a.id AND t.revoked_at IS NULL)
		FROM accounts a ORDER BY a.id`)
	if err != nil {
		return nil, nil, fmt.Errorf("list customers: %w", err)
	}
	customers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Customer, err error) {
		err = row.Scan(&c.ID, &c.Email, &c.Memoryspace, &c.CreatedAt, &c.DisabledAt, &c.Unlimited, &c.Admin,
			&c.LLMCallsToday, &c.Tokens)
		return c, err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list customers: %w", err)
	}
	byID := make(map[int64]*Customer, len(customers))
	for i := range customers {
		byID[customers[i].ID] = &customers[i]
	}

	rows, err = s.pool.Query(ctx, `
		SELECT o.account_id, coalesce(o.memoryspace, m.name), coalesce(o.label, ''), coalesce(o.memories, 0),
			coalesce(m.host, ''), coalesce(o.created_at, m.created_at)
		FROM account_memoryspaces o FULL JOIN memoryspaces m ON m.name = o.memoryspace
		ORDER BY 6, 2`)
	if err != nil {
		return nil, nil, fmt.Errorf("list memoryspaces of customers: %w", err)
	}
	var unowned []SpaceInfo
	var owner *int64
	var sp SpaceInfo
	if _, err := pgx.ForEachRow(rows, []any{&owner, &sp.Name, &sp.Label, &sp.Memories, &sp.Host, &sp.CreatedAt}, func() error {
		if owner == nil {
			unowned = append(unowned, sp)
		} else if c := byID[*owner]; c != nil {
			// An account made between the two queries is left for the next look.
			c.Spaces = append(c.Spaces, sp)
			c.Memories += sp.Memories
		}
		return nil
	}); err != nil {
		return nil, nil, fmt.Errorf("list memoryspaces of customers: %w", err)
	}
	return customers, unowned, nil
}
