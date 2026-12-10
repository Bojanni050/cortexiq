// Package auth provides the shared Bearer-token check used by the dashboard API
// and the MCP server. A token is either read-write or read-only; the resulting
// principal is put on the request context for the brain to enforce.
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/Bojanni050/cortexiq/internal/scope"
)

// Token is one API token definition. Tokens are configured as a JSON array in
// CORTEXIQ_API_TOKENS.
type Token struct {
	Name   string `json:"name"`
	Secret string `json:"token"`
	Scope  string `json:"scope"` // "rw" (default) or "ro"
	// Memoryspace is the memoryspace the token belongs to. Empty is the default
	// one.
	Memoryspace string `json:"memoryspace,omitempty"`
	// Memoryspaces, instead of Memoryspace, lets one token use several. The
	// first is where a call goes that names none.
	Memoryspaces []string `json:"memoryspaces,omitempty"`
	// LegacyNamespaces parses the removed namespace allowlist, which is no
	// longer enforced. It is kept so start-up can point at a config that still
	// carries it instead of dropping the restriction silently. Omitted from
	// JSON when absent, so a freshly generated token line does not advertise a
	// field with no meaning.
	LegacyNamespaces []string `json:"namespaces,omitempty"`
}

// Set is the tokens from the configuration, which do not change while the
// process runs, plus optionally the ones in the database.
type Set struct {
	tokens []Token
	legacy []string
	store  *Store
}

// UseStore also accepts the tokens in the database. They do not switch
// authentication on: that takes a configured token, so a server without one
// stays as open as it was. Call it before serving.
func (s *Set) UseStore(store *Store) { s.store = store }

// ParseSet builds the token set from CORTEXIQ_API_TOKENS (a JSON array of Token)
// plus CORTEXIQ_API_TOKEN, if set, as one extra full-access token. The two add
// up, so a dashboard token listed in the array cannot be lost by setting it.
// Both empty disables authentication (the historical behaviour).
func ParseSet(spec, fallback string) (*Set, error) {
	var tokens []Token
	var legacy []string
	if strings.TrimSpace(spec) != "" {
		if err := json.Unmarshal([]byte(spec), &tokens); err != nil {
			return nil, fmt.Errorf("CORTEXIQ_API_TOKENS is not a JSON array of tokens: %w", err)
		}
	}
	// The single token is appended rather than skipped, unless the same secret is
	// already in the list: the last entry with a matching secret wins, so a
	// duplicate would silently widen that token's scope.
	if fallback != "" {
		duplicate := false
		for _, t := range tokens {
			if t.Secret == fallback {
				duplicate = true
				break
			}
		}
		if !duplicate {
			tokens = append(tokens, Token{Name: "default", Secret: fallback})
		}
	}
	for i, t := range tokens {
		if t.Secret == "" {
			return nil, fmt.Errorf("token %d (%q) has an empty secret", i, t.Name)
		}
		switch t.Scope {
		case "", "rw", "ro":
		default:
			return nil, fmt.Errorf("token %d (%q) has invalid scope %q (want rw or ro)", i, t.Name, t.Scope)
		}
		if err := tokens[i].normalizeMemoryspaces(); err != nil {
			return nil, fmt.Errorf("token %d (%q): %w", i, t.Name, err)
		}
		if len(t.LegacyNamespaces) > 0 {
			name := t.Name
			if name == "" {
				name = fmt.Sprintf("token %d", i)
			}
			legacy = append(legacy, name)
		}
	}
	return &Set{tokens: tokens, legacy: legacy}, nil
}

// Enabled reports whether any token is configured.
func (s *Set) Enabled() bool { return s != nil && len(s.tokens) > 0 }

// normalizeMemoryspaces leaves Memoryspaces holding every memoryspace the token
// may use, and Memoryspace the first of them.
func (t *Token) normalizeMemoryspaces() error {
	names := t.Memoryspaces
	if len(names) == 0 {
		names = []string{t.Memoryspace}
	} else if t.Memoryspace != "" {
		return fmt.Errorf(`set "memoryspace" or "memoryspaces", not both`)
	}
	var out []string
	for _, name := range names {
		space, err := memoryspace.Normalize(name)
		if err != nil {
			return err
		}
		if !slices.Contains(out, space) {
			out = append(out, space)
		}
	}
	t.Memoryspace, t.Memoryspaces = out[0], out
	return nil
}

// Principal is the caller a request with this token acts as.
func (t Token) Principal() scope.Principal {
	return scope.Principal{Name: t.Name, ReadOnly: t.Scope == "ro", Memoryspace: t.Memoryspace, Memoryspaces: t.Memoryspaces}
}

// Secret returns one configured token secret and true when a token is set,
// preferring a token of the default memoryspace. It exists for in-process callers that must authenticate to another CortexIQ
// process — the dashboard scraping the MCP process's /metrics — not for request
// handling, which always goes through Require.
func (s *Set) Secret() (string, bool) {
	if s == nil {
		return "", false
	}
	for _, t := range s.tokens {
		if t.Memoryspace == "" {
			return t.Secret, true
		}
	}
	return "", false
}

// LegacyNamespaces lists the tokens whose definition still carries the removed
// "namespaces" allowlist. Callers log it, so a config that looks restricted but
// is not gets noticed.
func (s *Set) LegacyNamespaces() []string {
	if s == nil {
		return nil
	}
	return s.legacy
}

// authenticate finds the token whose secret matches. Every token is compared in
// constant time and the loop never exits early, so lookup does not reveal which
// token (if any) matched through timing.
func (s *Set) authenticate(secret string) (Token, bool) {
	have := sha256.Sum256([]byte(secret))
	var found Token
	matched := 0
	for _, t := range s.tokens {
		want := sha256.Sum256([]byte(t.Secret))
		if subtle.ConstantTimeCompare(have[:], want[:]) == 1 {
			found = t
			matched = 1
		}
	}
	return found, matched == 1
}

// Require wraps next so every request must carry a valid "Authorization: Bearer"
// header. An empty set disables authentication. On success the principal is put
// on the request context.
func Require(set *Set, next http.Handler) http.Handler {
	if !set.Enabled() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret, ok := bearerToken(r)
		if !ok {
			unauthorized(w)
			return
		}
		token, ok := set.Authenticate(r.Context(), secret)
		if !ok {
			unauthorized(w)
			return
		}
		ctx := scope.With(r.Context(), token.Principal())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireToken is the single-token convenience wrapper.
func RequireToken(token string, next http.Handler) http.Handler {
	set, _ := ParseSet("", token)
	return Require(set, next)
}

// Authenticate reports whether secret belongs to a configured or stored token.
// It is the same check Require performs, exposed so the MCP listener can try an
// API token first and an OAuth access token second, on one request. Configured
// tokens are checked first, so they keep working when the database does not.
func (s *Set) Authenticate(ctx context.Context, secret string) (Token, bool) {
	if t, ok := s.authenticate(secret); ok {
		return t, true
	}
	if s.store == nil {
		return Token{}, false
	}
	t, ok, err := s.store.lookup(ctx, secret)
	if err != nil {
		log.Printf("auth: %v", err)
		return Token{}, false
	}
	return t, ok
}

// Unauthorized writes the 401 with the caller's WWW-Authenticate challenge. The
// MCP endpoint passes a challenge that points at the protected-resource metadata;
// the dashboard keeps the plain realm.
func Unauthorized(w http.ResponseWriter, challenge string) {
	w.Header().Set("WWW-Authenticate", challenge)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized: missing or invalid API token"}` + "\n"))
}

func unauthorized(w http.ResponseWriter) {
	Unauthorized(w, `Bearer realm="cortexiq"`)
}

// BearerToken extracts a "Bearer" credential from the request. Exported for the
// MCP listener, which shares the header between static and OAuth tokens.
func BearerToken(r *http.Request) (string, bool) { return bearerToken(r) }

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const prefix = "bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}
