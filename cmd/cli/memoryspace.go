package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/Bojanni050/cortexiq/internal/scope"
	"github.com/Bojanni050/cortexiq/internal/webui"
	"github.com/mark3labs/mcp-go/server"
	"github.com/urfave/cli/v3"
)

func memoryspaceCreateCmd(ctx context.Context, cmd *cli.Command) error {
	name := strings.TrimSpace(cmd.Args().First())
	if name == "" {
		return errors.New("usage: cortexiq memoryspace create <name>")
	}
	bc := getBootstrap(cmd)
	m, err := memoryspace.NewStore(bc.Pool).Create(ctx, name)
	if err != nil {
		return err
	}
	// Set the schema up now, so a problem shows here and not at the first request.
	if _, err := bc.ForMemoryspace(ctx, m.Name); err != nil {
		return err
	}
	fmt.Printf("Memoryspace %q created (database %s).\n\n", m.Name, m.Database)
	fmt.Println("Make a token for it with:")
	fmt.Println()
	fmt.Printf("  cortexiq token new --name <app> --memoryspace %s\n", m.Name)
	return nil
}

func memoryspaceListCmd(ctx context.Context, cmd *cli.Command) error {
	bc := getBootstrap(cmd)
	list, err := memoryspace.NewStore(bc.Pool).List(ctx)
	if err != nil {
		return err
	}
	fmt.Println(memoryspace.Default)
	for _, m := range list {
		fmt.Println(m.Name)
	}
	return nil
}

// byMemoryspace sends a request to the memoryspace of its token: own for the
// default one, otherwise a handler built once per memoryspace. It runs behind
// authentication, and a memoryspace that cannot be opened is an error, never a
// reason to answer from another one.
func byMemoryspace(bc *bootstrap.Context, own http.Handler, build func(*bootstrap.Context) http.Handler) http.Handler {
	var mu sync.Mutex
	handlers := map[string]http.Handler{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := scope.From(r.Context())
		if p.Memoryspace == "" {
			own.ServeHTTP(w, r)
			return
		}
		child, err := bc.ForMemoryspace(r.Context(), p.Memoryspace)
		if err != nil {
			log.Printf("token %q: %v", p.Name, err)
			status := http.StatusServiceUnavailable
			if errors.Is(err, memoryspace.ErrNotFound) {
				status = http.StatusForbidden
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"the memoryspace of this token is not available"}` + "\n"))
			return
		}
		mu.Lock()
		h := handlers[p.Memoryspace]
		if h == nil {
			h = build(child)
			handlers[p.Memoryspace] = h
		}
		mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

// sharedPaths are the dashboard endpoints that show or change something all
// memoryspaces share: providers and their keys, model choices, prices, and the
// process-wide counters.
var sharedPaths = []string{"/api/v1/providers", "/api/v1/models", "/api/v1/prices", "/api/v1/metrics", "/metrics"}

// defaultMemoryspaceOnly refuses what is shared to tokens of other memoryspaces.
func defaultMemoryspaceOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, _ := scope.From(r.Context()); p.Memoryspace != "" {
			refuseShared(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func refuseShared(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`{"error":"shared between memoryspaces: use a token of the default one"}` + "\n"))
}

func isSharedPath(path string) bool {
	for _, s := range sharedPaths {
		if path == s || strings.HasPrefix(path, s+"/") {
			return true
		}
	}
	return false
}

func withoutShared(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSharedPath(r.URL.Path) {
			refuseShared(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// memoryspaceAPI is the dashboard API on another memoryspace's brain. ui is a
// copy, so the default handler stays untouched.
func memoryspaceAPI(ui webui.Handler, child *bootstrap.Context) http.Handler {
	ui.Brain = child.Brain
	ui.Route = nil
	return withoutShared(ui.API())
}

// transports is an MCP server of its own for one memoryspace: its tools hold
// that brain only, and its sessions are unknown to the other servers.
func (c *memoryspaceChooser) transports(child *bootstrap.Context) http.Handler {
	mcpServer := newMCPServer(child, c)
	sse := server.NewSSEServer(mcpServer, server.WithKeepAliveInterval(mcpKeepAliveInterval))
	streamable := server.NewStreamableHTTPServer(mcpServer, server.WithHeartbeatInterval(mcpKeepAliveInterval))
	return withoutShared(mcpHandler(sse, streamable, nil))
}

// memoryspacePoll is how soon a running server picks up a memoryspace that was
// created next to it.
var memoryspacePoll = 30 * time.Second

// forEachMemoryspace runs fn for every memoryspace except the default one,
// including ones created later, until ctx ends. One that cannot be opened is
// tried again and does not hold up the others. The context of fn ends when its
// memoryspace is deleted.
func forEachMemoryspace(ctx context.Context, bc *bootstrap.Context, fn func(context.Context, *bootstrap.Context)) {
	if bc.Pool == nil {
		return
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	running := map[string]context.CancelFunc{}
	defer func() {
		for _, stop := range running {
			stop()
		}
	}()
	t := time.NewTicker(memoryspacePoll)
	defer t.Stop()
	for {
		list, err := memoryspace.NewStore(bc.Pool).List(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("memoryspaces: %v", err)
		}
		exists := map[string]bool{}
		for _, m := range list {
			exists[m.Name] = true
			if running[m.Name] != nil {
				continue
			}
			child, err := bc.ForMemoryspace(ctx, m.Name)
			if err != nil {
				log.Printf("memoryspaces: %v", err)
				continue
			}
			own, stop := context.WithCancel(ctx)
			running[m.Name] = stop
			wg.Add(1)
			go func() {
				defer wg.Done()
				fn(own, child)
			}()
		}
		// A list that could not be read says nothing about what was deleted.
		if err == nil {
			for name, stop := range running {
				if !exists[name] {
					stop()
					delete(running, name)
					// Closing waits for connections in use, so not on this loop.
					go bc.ForgetMemoryspace(name)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// runWriteWorkers drains the queue of deferred writes in every memoryspace.
func runWriteWorkers(ctx context.Context, bc *bootstrap.Context) {
	work := func(ctx context.Context, c *bootstrap.Context) {
		c.Brain.RunWriteWorker(ctx, brain.WriteWorkerConfig{Retention: c.Config.WriteWorkerRetention})
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		forEachMemoryspace(ctx, bc, work)
	}()
	work(ctx, bc)
	<-done
}
