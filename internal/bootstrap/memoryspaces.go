package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/db"
	"github.com/Bojanni050/cortexiq/internal/embedder"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

// openSpace is one memoryspace being opened or already open. Its own lock keeps
// a slow or broken database from holding up the other memoryspaces.
type openSpace struct {
	mu  sync.Mutex
	ctx *Context
}

// ForMemoryspace returns the services of one memoryspace: c itself for the
// default one, otherwise a context with its own database and brain, opened (and
// migrated) on first use. Providers, model choices, prices and tokens are shared.
//
// An unknown name is an error. It never falls back to the default memoryspace.
func (c *Context) ForMemoryspace(ctx context.Context, name string) (*Context, error) {
	name, err := memoryspace.Normalize(name)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return c, nil
	}
	if c.Memoryspace != "" {
		return nil, errors.New("a memoryspace cannot open another one")
	}

	c.spacesMu.Lock()
	entry := c.spaces[name]
	if entry == nil {
		if c.spaces == nil {
			c.spaces = map[string]*openSpace{}
		}
		entry = &openSpace{}
		c.spaces[name] = entry
	}
	c.spacesMu.Unlock()

	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.ctx != nil {
		return entry.ctx, nil
	}
	// A failure is not remembered: the next call tries again.
	opened, err := c.openMemoryspace(ctx, name)
	if err != nil {
		return nil, err
	}
	entry.ctx = opened
	return opened, nil
}

func (c *Context) openMemoryspace(ctx context.Context, name string) (*Context, error) {
	m, err := memoryspace.NewStore(c.Pool).Get(ctx, name)
	if err != nil {
		return nil, err
	}
	// The request that happens to come first must not cancel a migration halfway.
	ctx = context.WithoutCancel(ctx)
	dsn, err := db.ForHost(c.Config.StoreDSN, m.Host)
	if err != nil {
		return nil, fmt.Errorf("open memoryspace %q: %w", name, err)
	}
	pool, err := db.OpenDatabase(ctx, dsn, m.Database, c.Config.EmbeddingModel, c.Config.VectorDim)
	if err != nil {
		return nil, fmt.Errorf("open memoryspace %q: %w", name, err)
	}
	logger := c.Logger.With("memoryspace", name)
	// The embedding cache lives in the memoryspace's own database, so deleting
	// the memoryspace leaves nothing of it behind.
	// A memoryspace of an account is held to that account's limits; one the
	// administrator made belongs to none, and these checks let it through.
	accounts := account.NewStore(c.Pool)
	gate := func(ctx context.Context) error { return accounts.AllowLLMCall(ctx, name) }
	shared, ok := c.reasoner.(*reasoner.OpenAI)
	if !ok {
		pool.Close()
		return nil, fmt.Errorf("open memoryspace %q: the reasoner cannot be limited", name)
	}
	br, err := newBrain(ctx, c.Config, logger, pool, embedder.NewCached(c.embedder, pool), shared.WithGate(gate), c.queries, gate)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("open memoryspace %q: %w", name, err)
	}
	br.SetWriteGate(func(ctx context.Context) error {
		var have int64
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM episodes WHERE deleted_at IS NULL").Scan(&have); err != nil {
			return fmt.Errorf("count memories: %w", err)
		}
		return accounts.AllowMemory(ctx, name, have)
	})
	sig, _, err := applyModelBindings(ctx, c.Registry, br, c.Config, "", gate)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("open memoryspace %q: %w", name, err)
	}
	return &Context{
		Memoryspace: name,
		Config:      c.Config,
		Brain:       br,
		Pool:        pool,
		Logger:      logger,
		Auth:        c.Auth,
		OAuth:       c.OAuth,
		Prices:      c.Prices,
		Registry:    c.Registry,
		bindingsSig: sig,
		gate:        gate,
	}, nil
}

func (c *Context) closeMemoryspaces() {
	c.spacesMu.Lock()
	defer c.spacesMu.Unlock()
	for _, entry := range c.spaces {
		entry.mu.Lock()
		if entry.ctx != nil {
			entry.ctx.Brain.Close()
			entry.ctx = nil
		}
		entry.mu.Unlock()
	}
}

// ForgetMemoryspace closes what this process holds open for a memoryspace that
// was deleted.
func (c *Context) ForgetMemoryspace(name string) {
	c.spacesMu.Lock()
	entry := c.spaces[name]
	delete(c.spaces, name)
	c.spacesMu.Unlock()
	if entry == nil {
		return
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.ctx != nil {
		entry.ctx.Brain.Close()
		entry.ctx = nil
	}
}
