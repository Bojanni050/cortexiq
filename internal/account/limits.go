package account

// What an account may use of the administrator's resources. A memoryspace that
// belongs to no account, the default one included, has no limits, and neither
// does an account the administrator marked as unlimited. Its use is still counted.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const (
	// MaxMemories is how many memories one account can keep, over all its
	// memoryspaces together.
	MaxMemories = 1000
	// MaxLLMCallsPerDay is how often a day (UTC) a language model is called for
	// one account: consolidation and answering questions both count.
	MaxLLMCallsPerDay = 200
)

var (
	// ErrMemoryLimit refuses a new memory.
	ErrMemoryLimit = fmt.Errorf("this account is at its limit of %d memories: delete some to store new ones", MaxMemories)
	// ErrLLMLimit refuses a call to a language model.
	ErrLLMLimit = fmt.Errorf("this account used its %d AI calls for today: they are available again after midnight UTC", MaxLLMCallsPerDay)
)

// owner is the account a memoryspace belongs to, if any.
func (s *Store) owner(ctx context.Context, space string) (id int64, unlimited, owned bool, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT a.id, a.unlimited FROM account_memoryspaces m JOIN accounts a ON a.id = m.account_id
		WHERE m.memoryspace = $1`, space).Scan(&id, &unlimited)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, false, nil
	}
	if err != nil {
		return 0, false, false, fmt.Errorf("look up memoryspace owner: %w", err)
	}
	return id, unlimited, true, nil
}

// AllowMemory decides whether one more memory fits. have is the number of
// memories the memoryspace holds now; the other memoryspaces of the account count
// with what they held at their last write.
func (s *Store) AllowMemory(ctx context.Context, space string, have int64) error {
	id, unlimited, owned, err := s.owner(ctx, space)
	if err != nil || !owned {
		return err
	}
	var others int64
	if err := s.pool.QueryRow(ctx,
		"SELECT coalesce(sum(memories), 0) FROM account_memoryspaces WHERE account_id = $1 AND memoryspace <> $2",
		id, space,
	).Scan(&others); err != nil {
		return fmt.Errorf("count memories: %w", err)
	}
	fits := unlimited || others+have < MaxMemories
	if fits {
		have++
	}
	if _, err := s.pool.Exec(ctx, "UPDATE account_memoryspaces SET memories = $2 WHERE memoryspace = $1", space, have); err != nil {
		return fmt.Errorf("record memories: %w", err)
	}
	if !fits {
		return ErrMemoryLimit
	}
	return nil
}

// AllowLLMCall counts one call to a language model, or refuses it.
func (s *Store) AllowLLMCall(ctx context.Context, space string) error {
	id, unlimited, owned, err := s.owner(ctx, space)
	if err != nil || !owned {
		return err
	}
	// One statement, so simultaneous calls cannot pass the limit together.
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO account_llm_usage AS u (account_id, day, calls)
		VALUES ($1, (now() AT TIME ZONE 'utc')::date, 1)
		ON CONFLICT (account_id, day) DO UPDATE SET calls = u.calls + 1 WHERE $3::boolean OR u.calls < $2`,
		id, MaxLLMCallsPerDay, unlimited)
	if err != nil {
		return fmt.Errorf("count AI call: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLLMLimit
	}
	return nil
}

// Usage is what an account has used.
type Usage struct {
	Memories      int64
	LLMCallsToday int64
}

// Usage reads the account's use against MaxMemories and MaxLLMCallsPerDay.
func (s *Store) Usage(ctx context.Context, accountID int64) (Usage, error) {
	var u Usage
	if err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT coalesce(sum(memories), 0) FROM account_memoryspaces WHERE account_id = $1),
			(SELECT coalesce(sum(calls), 0) FROM account_llm_usage
			 WHERE account_id = $1 AND day = (now() AT TIME ZONE 'utc')::date)`,
		accountID,
	).Scan(&u.Memories, &u.LLMCallsToday); err != nil {
		return Usage{}, fmt.Errorf("read usage: %w", err)
	}
	return u, nil
}
