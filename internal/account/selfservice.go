package account

// What a signed-in account can make for itself: memoryspaces, and API tokens that
// reach them. Every statement is tied to the account's id, so one account cannot
// name another's memoryspace or token.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	// MaxMemoryspaces caps the databases one account can have created.
	MaxMemoryspaces = 3
	// MaxTokens caps the tokens of one account that work at the same time.
	MaxTokens = 10
	maxName   = 40
)

var (
	// ErrName means a label or token name is empty, too long or not plain text.
	ErrName = fmt.Errorf("a name has 1 to %d characters", maxName)
	// ErrReservedName means a label cannot be used in the address of a
	// memoryspace: "." and ".." are lost there, and "default" is the default one.
	ErrReservedName = errors.New("this name is reserved")
	// ErrLabelTaken means the account already has a memoryspace with this label.
	ErrLabelTaken = errors.New("you already have a memoryspace with this name")
	// ErrTooMany means the account is at its limit.
	ErrTooMany = errors.New("you are at the maximum")
	// ErrNotYours means the account does not own that memoryspace.
	ErrNotYours = errors.New("no such memoryspace")
)

// Space is one memoryspace of an account.
type Space struct {
	Name      string
	Label     string
	CreatedAt time.Time
}

func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxName || strings.ContainsFunc(s, unicode.IsControl) {
		return "", ErrName
	}
	return s, nil
}

func cleanLabel(s string) (string, error) {
	s, err := cleanName(s)
	if err == nil && (s == "." || s == ".." || s == memoryspace.Default) {
		err = ErrReservedName
	}
	return s, err
}

// Spaces lists the account's memoryspaces, oldest first.
func (s *Store) Spaces(ctx context.Context, accountID int64) ([]Space, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT memoryspace, label, created_at FROM account_memoryspaces WHERE account_id = $1 ORDER BY created_at, memoryspace", accountID)
	if err != nil {
		return nil, fmt.Errorf("list memoryspaces of account: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Space])
}

// Owns reports whether the memoryspace is the account's.
func (s *Store) Owns(ctx context.Context, accountID int64, space string) (bool, error) {
	var ok bool
	if err := s.pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM account_memoryspaces WHERE account_id = $1 AND memoryspace = $2)",
		accountID, space,
	).Scan(&ok); err != nil {
		return false, fmt.Errorf("look up memoryspace owner: %w", err)
	}
	return ok, nil
}

// CreateSpace makes another memoryspace for the account.
func (s *Store) CreateSpace(ctx context.Context, accountID int64, label string) (Space, error) {
	label, err := cleanLabel(label)
	if err != nil {
		return Space{}, err
	}
	name, err := newSpaceName()
	if err != nil {
		return Space{}, err
	}
	// The row is claimed before the database is made, with the account locked, so
	// simultaneous requests cannot pass the limit together.
	sp := Space{Name: name, Label: label}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var unlimited bool
		if err := tx.QueryRow(ctx, "SELECT unlimited FROM accounts WHERE id = $1 FOR UPDATE", accountID).Scan(&unlimited); err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		var count int
		var taken bool
		if err := tx.QueryRow(ctx,
			"SELECT count(*), coalesce(bool_or(label = $2), false) FROM account_memoryspaces WHERE account_id = $1",
			accountID, label,
		).Scan(&count, &taken); err != nil {
			return fmt.Errorf("count memoryspaces: %w", err)
		}
		if taken {
			return ErrLabelTaken
		}
		if !unlimited && count >= MaxMemoryspaces {
			return ErrTooMany
		}
		return tx.QueryRow(ctx,
			"INSERT INTO account_memoryspaces (memoryspace, account_id, label) VALUES ($1, $2, $3) RETURNING created_at",
			name, accountID, label,
		).Scan(&sp.CreatedAt)
	})
	if err != nil {
		return Space{}, err
	}
	if _, err := memoryspace.NewStore(s.pool).Create(ctx, name); err != nil {
		if _, cleanup := s.pool.Exec(context.WithoutCancel(ctx), "DELETE FROM account_memoryspaces WHERE memoryspace = $1", name); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
		return Space{}, err
	}
	return sp, nil
}

// Token is an account's API token as it can be shown, without its secret.
type Token struct {
	ID          int64
	Name        string
	ReadOnly    bool
	Memoryspace string
	CreatedAt   time.Time
}

// Tokens lists the account's tokens that still work, oldest first.
func (s *Store) Tokens(ctx context.Context, accountID int64) ([]Token, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, scope = 'ro', memoryspaces[1], created_at
		FROM api_tokens WHERE account_id = $1 AND revoked_at IS NULL ORDER BY id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list tokens of account: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Token])
}

// CreateToken makes a token for one memoryspace of the account and returns its
// secret, which cannot be read back later.
func (s *Store) CreateToken(ctx context.Context, accountID int64, name, space string, readOnly bool) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	secret, hashed, err := auth.NewSecret()
	if err != nil {
		return "", err
	}
	scope := "rw"
	if readOnly {
		scope = "ro"
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var unlimited, admin bool
		if err := tx.QueryRow(ctx,
			"SELECT unlimited, admin FROM accounts WHERE id = $1 AND disabled_at IS NULL FOR UPDATE",
			accountID,
		).Scan(&unlimited, &admin); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotYours
			}
			return fmt.Errorf("lock account: %w", err)
		}
		var may bool
		if space == memoryspace.Default {
			may = admin
		} else {
			if err := tx.QueryRow(ctx,
				"SELECT EXISTS (SELECT 1 FROM account_memoryspaces WHERE account_id = $1 AND memoryspace = $2)",
				accountID, space,
			).Scan(&may); err != nil {
				return fmt.Errorf("look up memoryspace owner: %w", err)
			}
		}
		if !may {
			return ErrNotYours
		}
		var count int
		if err := tx.QueryRow(ctx,
			"SELECT count(*) FROM api_tokens WHERE account_id = $1 AND revoked_at IS NULL", accountID,
		).Scan(&count); err != nil {
			return fmt.Errorf("count tokens: %w", err)
		}
		if !unlimited && count >= MaxTokens {
			return ErrTooMany
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO api_tokens (name, hash, scope, memoryspaces, account_id) VALUES ($1, $2, $3, $4, $5)",
			name, hashed, scope, []string{space}, accountID,
		); err != nil {
			return fmt.Errorf("store token: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

// RevokeToken stops one of the account's own tokens from working.
func (s *Store) RevokeToken(ctx context.Context, accountID, tokenID int64) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE api_tokens SET revoked_at = now() WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL",
		tokenID, accountID)
	if err != nil {
		return fmt.Errorf("revoke token %d: %w", tokenID, err)
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrTokenNotFound
	}
	return nil
}

// ErrLastSpace means this is the only memoryspace the account has.
var ErrLastSpace = errors.New("this is your only memoryspace")

// RenameSpace changes what the account calls one of its memoryspaces.
func (s *Store) RenameSpace(ctx context.Context, accountID int64, space, label string) error {
	label, err := cleanLabel(label)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx,
		"UPDATE account_memoryspaces SET label = $3 WHERE account_id = $1 AND memoryspace = $2",
		accountID, space, label)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrLabelTaken
	}
	if err != nil {
		return fmt.Errorf("rename memoryspace: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotYours
	}
	return nil
}

// DeleteSpace removes one memoryspace of the account, with everything stored in
// it and the tokens that reach it. It cannot be undone. The last one stays: an
// account without a memoryspace has nothing to sign in to.
func (s *Store) DeleteSpace(ctx context.Context, accountID int64, space string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// With the account locked, two deletions cannot both leave "one other".
		var first string
		if err := tx.QueryRow(ctx, "SELECT memoryspace FROM accounts WHERE id = $1 FOR UPDATE", accountID).Scan(&first); err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		tag, err := tx.Exec(ctx, "DELETE FROM account_memoryspaces WHERE account_id = $1 AND memoryspace = $2", accountID, space)
		if err != nil {
			return fmt.Errorf("delete memoryspace: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotYours
		}
		var next string
		err = tx.QueryRow(ctx,
			"SELECT memoryspace FROM account_memoryspaces WHERE account_id = $1 ORDER BY created_at, memoryspace LIMIT 1", accountID,
		).Scan(&next)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLastSpace
		}
		if err != nil {
			return fmt.Errorf("find another memoryspace: %w", err)
		}
		// A sign-in opens accounts.memoryspace, so it has to name one that exists.
		if first == space {
			if _, err := tx.Exec(ctx, "UPDATE accounts SET memoryspace = $2 WHERE id = $1", accountID, next); err != nil {
				return fmt.Errorf("choose another memoryspace: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM api_tokens WHERE account_id = $1 AND $2 = ANY (memoryspaces)", accountID, space); err != nil {
			return fmt.Errorf("delete tokens: %w", err)
		}
		// Last, so a failure rolls the rest back and it can be tried again.
		return memoryspace.NewStore(s.pool).Delete(ctx, space)
	})
}
