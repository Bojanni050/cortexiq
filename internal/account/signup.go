package account

// Signing up: someone without an account asks for a link, and the account is
// made when the link is used. That proves the address before a database is
// created for it.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// NewSignupLink makes the secret for a link that creates an account. ok is
// false, without an error, when there is nothing to send: the address already has
// an account (a disabled one included), or enough links already.
func (s *Store) NewSignupLink(ctx context.Context, email string) (secret string, ok bool, err error) {
	if _, err := s.pool.Exec(ctx, "DELETE FROM signup_links WHERE expires_at < now()"); err != nil {
		return "", false, fmt.Errorf("clean up signup links: %w", err)
	}
	secret, err = newSecret()
	if err != nil {
		return "", false, err
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO signup_links (hash, email, expires_at)
		SELECT $1, $2::text, now() + $3::interval
		WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE email = $2::text)
		  AND (SELECT count(*) FROM signup_links WHERE email = $2::text) < $4`,
		hash(secret), email, LinkLifetime, linksPerWindow)
	if err != nil {
		return "", false, fmt.Errorf("store signup link: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return "", false, nil
	}
	return secret, true, nil
}

// SignUp uses up a signup link, makes the account and signs it in.
func (s *Store) SignUp(ctx context.Context, link string) (session string, a Account, err error) {
	// Every link of the address goes in the same statement, so two of them used
	// at once cannot both create an account.
	rows, err := s.pool.Query(ctx, `
		DELETE FROM signup_links WHERE email IN
			(SELECT email FROM signup_links WHERE hash = $1 AND expires_at > now())
		RETURNING email`, hash(link))
	if err != nil {
		return "", Account{}, fmt.Errorf("redeem signup link: %w", err)
	}
	emails, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", Account{}, fmt.Errorf("redeem signup link: %w", err)
	}
	if len(emails) == 0 {
		return "", Account{}, ErrLinkInvalid
	}
	a, err = s.Create(ctx, emails[0])
	// The administrator made the account in the meantime: they can ask for a
	// login link.
	if errors.Is(err, ErrExists) {
		return "", Account{}, ErrLinkInvalid
	}
	if err != nil {
		return "", Account{}, err
	}
	session, err = newSecret()
	if err != nil {
		return "", Account{}, err
	}
	if _, err := s.pool.Exec(ctx,
		"INSERT INTO sessions (hash, account_id, expires_at) VALUES ($1, $2, now() + $3::interval)",
		hash(session), a.ID, SessionLifetime,
	); err != nil {
		return "", Account{}, fmt.Errorf("store session: %w", err)
	}
	return session, a, nil
}
