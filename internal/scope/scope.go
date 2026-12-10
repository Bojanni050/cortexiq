// Package scope carries the authenticated principal (the token's read/write
// scope and memoryspace) through a request context so the brain can enforce it uniformly for the
// dashboard API and the MCP server.
package scope

import (
	"context"
)

// Principal is the authenticated caller for one request.
type Principal struct {
	Name     string
	ReadOnly bool
	// Memoryspace is the memoryspace a call goes to when it names none; "" is
	// the default one. It comes from the token, never from the request.
	Memoryspace string
	// Memoryspaces is every memoryspace the token may use, Memoryspace
	// included. An MCP call picks one of them; empty means Memoryspace only.
	Memoryspaces []string
}

type ctxKey struct{}

// With attaches p to ctx. Internal (system) calls carry no principal at all,
// which is what distinguishes them from an authenticated request.
func With(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// From returns the request principal, if any.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// ReadOnly reports whether the caller may only read.
func ReadOnly(ctx context.Context) bool {
	p, _ := From(ctx)
	return p.ReadOnly
}
