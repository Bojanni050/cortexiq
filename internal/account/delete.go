package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
)

// Delete removes an account with everything it stored: its memoryspaces, their
// databases and its tokens. It cannot be undone. Server backups made earlier are
// not touched. It returns the memoryspaces that are gone.
//
// The account is disabled first, so nothing reaches it while this runs. When it
// fails halfway, the account stays disabled and calling Delete again finishes.
func (s *Store) Delete(ctx context.Context, email string) ([]string, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	var id int64
	err = s.pool.QueryRow(ctx,
		"UPDATE accounts SET disabled_at = coalesce(disabled_at, now()) WHERE email = $1 RETURNING id", email,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("disable account: %w", err)
	}
	spaces, err := s.Spaces(ctx, id)
	if err != nil {
		return nil, err
	}
	var gone []string
	for _, sp := range spaces {
		if err := memoryspace.NewStore(s.pool).Delete(ctx, sp.Name); err != nil {
			return gone, err
		}
		gone = append(gone, sp.Name)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM signup_links WHERE email = $1", email); err != nil {
			return err
		}
		// Tokens, sessions, login links and usage go with the account.
		_, err := tx.Exec(ctx, "DELETE FROM accounts WHERE id = $1", id)
		return err
	})
	if err != nil {
		return gone, fmt.Errorf("delete account: %w", err)
	}
	return gone, nil
}
