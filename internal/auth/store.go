package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// storedPrefix marks a secret that lives in the database, so any other bearer
// value is refused without a query.
const storedPrefix = "cxq_pat_"

// ErrTokenNotFound means no live token has that id.
var ErrTokenNotFound = errors.New("token not found or already revoked")

// StoredToken is a token in the database as it can be shown: without its secret,
// which is not stored.
type StoredToken struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Scope        string     `json:"scope"`
	Memoryspaces []string   `json:"memoryspaces"`
	CreatedAt    time.Time  `json:"created_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
}

// Store keeps tokens in the main database, so one can be made or revoked without
// restarting the server.
type Store struct{ pool *pgxpool.Pool }

// NewStore wraps the pool of the main database.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Create makes a token and returns its secret, which cannot be read back later.
// Every memoryspace must exist; none means the default one.
func (s *Store) Create(ctx context.Context, name, scope string, memoryspaces []string) (string, StoredToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", StoredToken{}, errors.New("a token needs a name")
	}
	switch scope {
	case "":
		scope = "rw"
	case "rw", "ro":
	default:
		return "", StoredToken{}, fmt.Errorf("invalid scope %q (want rw or ro)", scope)
	}
	t := Token{Memoryspaces: memoryspaces}
	if err := t.normalizeMemoryspaces(); err != nil {
		return "", StoredToken{}, err
	}
	spaces := memoryspace.NewStore(s.pool)
	names := make([]string, len(t.Memoryspaces))
	for i, space := range t.Memoryspaces {
		if space == "" {
			names[i] = memoryspace.Default
			continue
		}
		if _, err := spaces.Get(ctx, space); err != nil {
			return "", StoredToken{}, err
		}
		names[i] = space
	}

	secret, hashed, err := NewSecret()
	if err != nil {
		return "", StoredToken{}, err
	}

	created := StoredToken{Name: name, Scope: scope, Memoryspaces: names}
	if err := s.pool.QueryRow(ctx,
		"INSERT INTO api_tokens (name, hash, scope, memoryspaces) VALUES ($1, $2, $3, $4) RETURNING id, created_at",
		name, hashed, scope, names,
	).Scan(&created.ID, &created.CreatedAt); err != nil {
		return "", StoredToken{}, fmt.Errorf("store token: %w", err)
	}
	return secret, created, nil
}

// NewSecret makes the secret of a database token, and the hash to store.
func NewSecret() (secret string, hashed []byte, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generate token: %w", err)
	}
	secret = storedPrefix + base64.RawURLEncoding.EncodeToString(buf)
	return secret, hashSecret(secret), nil
}

// List returns every token, revoked ones included, oldest first.
func (s *Store) List(ctx context.Context) ([]StoredToken, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT id, name, scope, memoryspaces, created_at, revoked_at FROM api_tokens ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[StoredToken])
}

// Revoke stops a token from working, from the next request on. The row stays, so
// it remains visible that the token existed.
func (s *Store) Revoke(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE api_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL", id)
	if err != nil {
		return fmt.Errorf("revoke token %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("token %d: %w", id, ErrTokenNotFound)
	}
	return nil
}

// lookup finds the live token with this secret. It is not cached: a revoked token
// has to stop working at once.
func (s *Store) lookup(ctx context.Context, secret string) (Token, bool, error) {
	if !strings.HasPrefix(secret, storedPrefix) {
		return Token{}, false, nil
	}
	var t Token
	var names []string
	err := s.pool.QueryRow(ctx,
		// The token of a disabled account stops working with it.
		`SELECT t.name, t.scope, t.memoryspaces FROM api_tokens t
		 LEFT JOIN accounts a ON a.id = t.account_id
		 WHERE t.hash = $1 AND t.revoked_at IS NULL AND a.disabled_at IS NULL`,
		hashSecret(secret),
	).Scan(&t.Name, &t.Scope, &names)
	if errors.Is(err, pgx.ErrNoRows) {
		return Token{}, false, nil
	}
	if err != nil {
		return Token{}, false, fmt.Errorf("look up token: %w", err)
	}
	t.Memoryspaces = names
	if err := t.normalizeMemoryspaces(); err != nil {
		return Token{}, false, fmt.Errorf("token %q: %w", t.Name, err)
	}
	return t, true, nil
}

// hashSecret is what is stored. A plain hash is enough: the secret is 32 random
// bytes, so there is nothing to guess.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}
