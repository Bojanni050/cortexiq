// Package account keeps the people who sign in to the dashboard: each has one
// memoryspace of their own, and signs in with a link sent by e-mail.
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// LinkLifetime is how long a login link works. It works once.
	LinkLifetime = 15 * time.Minute
	// SessionLifetime is how long a sign-in lasts.
	SessionLifetime = 30 * 24 * time.Hour
	// linksPerWindow caps the mails one address can be sent within LinkLifetime,
	// so the sign-in form cannot be used to flood a mailbox.
	linksPerWindow = 3
)

var (
	// ErrInvalidEmail means the text is not a plain e-mail address.
	ErrInvalidEmail = errors.New("not an e-mail address")
	// ErrExists means the address already has an account.
	ErrExists = errors.New("an account for this address already exists")
	// ErrNotFound means no active account has that address.
	ErrNotFound = errors.New("no active account for this address")
	// ErrLinkInvalid means the login link is unknown, used or expired.
	ErrLinkInvalid = errors.New("this login link is no longer valid")
)

// Account is one person who can sign in.
type Account struct {
	ID          int64      `json:"id"`
	Email       string     `json:"email"`
	Memoryspace string     `json:"memoryspace"`
	CreatedAt   time.Time  `json:"created_at"`
	DisabledAt  *time.Time `json:"disabled_at,omitempty"`
	// Unlimited accounts are not held to the limits.
	Unlimited bool `json:"unlimited,omitempty"`
	// Admin is the administrator's own account: it also reaches the default
	// memoryspace. That one is not among its Spaces, so nothing that removes the
	// account or a memoryspace can touch it.
	Admin bool `json:"admin,omitempty"`
}

// Store reads and writes accounts in the main database.
type Store struct{ pool *pgxpool.Pool }

// NewStore wraps the pool of the main database.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// NormalizeEmail accepts a bare address only and lowercases it.
func NormalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return "", ErrInvalidEmail
	}
	return s, nil
}

// Create makes an account with a new, empty memoryspace. The caller has to be
// sure about the address: creating an account creates a database.
func (s *Store) Create(ctx context.Context, email string) (Account, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return Account{}, err
	}
	var taken bool
	if err := s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE email = $1)", email).Scan(&taken); err != nil {
		return Account{}, fmt.Errorf("look up account: %w", err)
	}
	if taken {
		return Account{}, ErrExists
	}

	name, err := newSpaceName()
	if err != nil {
		return Account{}, err
	}
	space, err := memoryspace.NewStore(s.pool).Create(ctx, name)
	if err != nil {
		return Account{}, err
	}

	a := Account{Email: email, Memoryspace: space.Name}
	if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			"INSERT INTO accounts (email, memoryspace) VALUES ($1, $2) RETURNING id, created_at",
			a.Email, a.Memoryspace,
		).Scan(&a.ID, &a.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			"INSERT INTO account_memoryspaces (memoryspace, account_id, label) VALUES ($1, $2, 'main')",
			a.Memoryspace, a.ID)
		return err
	}); err != nil {
		return Account{}, fmt.Errorf("store account (memoryspace %s was created and is unused): %w", space.Name, err)
	}
	return a, nil
}

// newSpaceName says nothing about the person: it ends up in a database name and
// in logs.
func newSpaceName() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate memoryspace name: %w", err)
	}
	return "a-" + hex.EncodeToString(buf), nil
}

// List returns every account, disabled ones included, oldest first.
func (s *Store) List(ctx context.Context) ([]Account, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, email, memoryspace, created_at, disabled_at, unlimited, admin FROM accounts ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
}

// SetUnlimited lifts the limits of an account, or puts them back.
func (s *Store) SetUnlimited(ctx context.Context, email string, unlimited bool) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx,
		"UPDATE accounts SET unlimited = $2 WHERE email = $1 AND disabled_at IS NULL", email, unlimited)
	if err != nil {
		return fmt.Errorf("change account limits: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetAdmin makes an account the administrator's own, or takes that away again,
// with the tokens it made for the default memoryspace.
func (s *Store) SetAdmin(ctx context.Context, email string, admin bool) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx,
			"UPDATE accounts SET admin = $2 WHERE email = $1 AND disabled_at IS NULL RETURNING id", email, admin,
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("change account: %w", err)
		}
		if admin {
			return nil
		}
		if _, err := tx.Exec(ctx,
			"UPDATE api_tokens SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL AND $2 = ANY (memoryspaces)",
			id, memoryspace.Default,
		); err != nil {
			return fmt.Errorf("revoke tokens of the default memoryspace: %w", err)
		}
		return nil
	})
}

// Disable signs the account out everywhere, revokes its tokens and stops new
// sign-ins. Its memories stay.
func (s *Store) Disable(ctx context.Context, email string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx,
			"UPDATE accounts SET disabled_at = now() WHERE email = $1 AND disabled_at IS NULL RETURNING id", email,
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("disable account: %w", err)
		}
		for _, q := range []string{
			"DELETE FROM sessions WHERE account_id = $1",
			"DELETE FROM login_links WHERE account_id = $1",
			"UPDATE api_tokens SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL",
		} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return fmt.Errorf("disable account: %w", err)
			}
		}
		return nil
	})
}

// NewLoginLink makes the secret for a login link. ok is false, without an error,
// when there is nothing to send: no active account, or enough links already.
func (s *Store) NewLoginLink(ctx context.Context, email string) (secret string, ok bool, err error) {
	if _, err := s.pool.Exec(ctx, "DELETE FROM login_links WHERE expires_at < now()"); err != nil {
		return "", false, fmt.Errorf("clean up login links: %w", err)
	}
	secret, err = newSecret()
	if err != nil {
		return "", false, err
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO login_links (hash, account_id, expires_at)
		SELECT $1, a.id, now() + $3::interval FROM accounts a
		WHERE a.email = $2 AND a.disabled_at IS NULL
		  AND (SELECT count(*) FROM login_links l WHERE l.account_id = a.id) < $4`,
		hash(secret), email, LinkLifetime, linksPerWindow)
	if err != nil {
		return "", false, fmt.Errorf("store login link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return "", false, nil
	}
	return secret, true, nil
}

// Redeem uses up a login link and starts a session.
func (s *Store) Redeem(ctx context.Context, link string) (session string, a Account, err error) {
	session, err = newSecret()
	if err != nil {
		return "", Account{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE login_links l SET used_at = now()
			FROM accounts a
			WHERE l.hash = $1 AND l.used_at IS NULL AND l.expires_at > now()
			  AND a.id = l.account_id AND a.disabled_at IS NULL
			RETURNING a.id, a.email, a.memoryspace, a.created_at`,
			hash(link),
		).Scan(&a.ID, &a.Email, &a.Memoryspace, &a.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLinkInvalid
		}
		if err != nil {
			return fmt.Errorf("redeem login link: %w", err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE expires_at < now()"); err != nil {
			return fmt.Errorf("clean up sessions: %w", err)
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO sessions (hash, account_id, expires_at) VALUES ($1, $2, now() + $3::interval)",
			hash(session), a.ID, SessionLifetime,
		); err != nil {
			return fmt.Errorf("store session: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", Account{}, err
	}
	return session, a, nil
}

// Session finds the account signed in with this session.
func (s *Store) Session(ctx context.Context, session string) (Account, bool, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.email, a.memoryspace, a.created_at, a.unlimited, a.admin
		FROM sessions s JOIN accounts a ON a.id = s.account_id
		WHERE s.hash = $1 AND s.expires_at > now() AND a.disabled_at IS NULL`,
		hash(session),
	).Scan(&a.ID, &a.Email, &a.Memoryspace, &a.CreatedAt, &a.Unlimited, &a.Admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, false, nil
	}
	if err != nil {
		return Account{}, false, fmt.Errorf("look up session: %w", err)
	}
	return a, true, nil
}

// EndSession signs one session out.
func (s *Store) EndSession(ctx context.Context, session string) error {
	if _, err := s.pool.Exec(ctx, "DELETE FROM sessions WHERE hash = $1", hash(session)); err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	return nil
}

// newSecret returns 32 random bytes, safe in a URL and in a cookie.
func newSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// hash is what is stored. A plain hash is enough for 32 random bytes.
func hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}
