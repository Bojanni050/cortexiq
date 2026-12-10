package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
)

// TestMemoryspacesAreSeparateIntegration runs the real server stack over two
// memoryspaces and checks that neither can see the other, over REST and MCP.
func TestMemoryspacesAreSeparateIntegration(t *testing.T) {
	dsn := os.Getenv("CORTEXIQ_TEST_DSN")
	if dsn == "" {
		t.Skip("CORTEXIQ_TEST_DSN not set")
	}
	ctx := context.Background()

	// A database of its own: this test fixes the vector dimension.
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	main := fmt.Sprintf("cortexiq_msit_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+main); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		for _, name := range []string{main + "_ms_prive", main} {
			if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
				t.Logf("drop %s: %v", name, err)
			}
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	u.Path = "/" + main

	// Every text gets the same embedding, so a search that could reach the
	// other memoryspace would certainly find its memory.
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/embeddings") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"object":"embedding","index":0,"embedding":[1,0,0,0]}],"model":"test","usage":{"prompt_tokens":1,"total_tokens":1}}`))
	}))
	t.Cleanup(models.Close)

	for k, v := range map[string]string{
		"CORTEXIQCONFIG":           "does-not-exist.env",
		"CORTEXIQ_POSTGRES_DSN":    u.String(),
		"CORTEXIQ_VECTOR_DIM":      "4",
		"CORTEXIQ_MAX_RESULT_SIZE": "50",
		"CORTEXIQ_OPENAI_API_KEY":  "test",
		"CORTEXIQ_OPENAI_BASE_URL": models.URL,
		"CORTEXIQ_EMBEDDING_MODEL": "test",
		"CORTEXIQ_REASONER_MODEL":  "test",
		"CORTEXIQ_CONTEXT_TTL":     "1h",
		"CORTEXIQ_HTTP_ADDR":       ":0",
		"CORTEXIQ_LOG_LEVEL":       "error",
		"CORTEXIQ_LOG_FORMAT":      "text",
		"CORTEXIQ_API_TOKEN":       "",
		"CORTEXIQ_API_TOKENS": `[
			{"name": "werk", "token": "werk-secret"},
			{"name": "prive", "token": "prive-secret", "memoryspace": "prive"},
			{"name": "weg", "token": "weg-secret", "memoryspace": "bestaat-niet"}
		]`,
	} {
		t.Setenv(k, v)
	}

	bc, err := bootstrap.New(ctx)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = bc.Close() })
	if _, err := memoryspace.NewStore(bc.Pool).Create(ctx, "prive"); err != nil {
		t.Fatalf("create memoryspace: %v", err)
	}
	if _, err := memoryspace.NewStore(bc.Pool).Create(ctx, "prive"); err == nil {
		t.Fatal("creating the same memoryspace twice must fail")
	}

	// The same path in both: a path is only unique within its memoryspace.
	for _, name := range []string{"", "prive"} {
		space, err := bc.ForMemoryspace(ctx, name)
		if err != nil {
			t.Fatalf("open memoryspace %q: %v", name, err)
		}
		if _, err := space.Brain.CreateNamespace(ctx, "/zelfde/pad", "pad", ""); err != nil {
			t.Fatalf("create namespace in %q: %v", name, err)
		}
	}

	api := newHTTPMux(bc)
	call := func(token, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	remember := func(token, content string) {
		body, _ := json.Marshal(map[string]string{"content": content, "namespace": "/zelfde/pad"})
		if rec := call(token, http.MethodPost, "/api/v1/remember", string(body)); rec.Code >= 300 {
			t.Fatalf("remember as %s: %d %s", token, rec.Code, rec.Body)
		}
	}
	remember("werk-secret", "De offerte voor de klant gaat vrijdag de deur uit.")
	remember("prive-secret", "De verjaardag van oma is op de derde zondag.")

	check := func(what, got, own, other string) {
		t.Helper()
		if !strings.Contains(got, own) {
			t.Errorf("%s: own memory %q missing: %s", what, own, got)
		}
		if strings.Contains(got, other) {
			t.Errorf("%s: sees the other memoryspace: %s", what, got)
		}
	}
	list := "/api/v1/episodes?namespaces=/"
	check("REST werk", call("werk-secret", http.MethodGet, list, "").Body.String(), "offerte", "verjaardag")
	check("REST prive", call("prive-secret", http.MethodGet, list, "").Body.String(), "verjaardag", "offerte")

	// The same two over MCP, through the real router.
	own := mcpHandler(nil, nil, nil)
	mcpSrv := httptest.NewServer(bc.OAuth.RequireMCP(bc.Auth, byMemoryspace(bc, own, memoryspaceMCP)))
	t.Cleanup(mcpSrv.Close)
	privateRecall := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"recall","arguments":{"query":"offerte verjaardag","namespaces":"/"}}}`
	h := mcpSrv.Config.Handler
	initialized := postJSON(t, h, "/mcp", "prive-secret", initializeBody())
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(privateRecall))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer prive-secret")
	req.Header.Set("Mcp-Session-Id", initialized.Header().Get("Mcp-Session-Id"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	check("MCP prive", rec.Body.String(), "verjaardag", "offerte")

	// Shared settings are out of reach, and an unknown memoryspace is refused
	// instead of answered from the default one.
	if got := call("prive-secret", http.MethodGet, "/api/v1/providers", "").Code; got != http.StatusForbidden {
		t.Errorf("providers with a private token: %d, want 403", got)
	}
	if got := call("prive-secret", http.MethodGet, "/metrics", "").Code; got != http.StatusForbidden {
		t.Errorf("metrics with a private token: %d, want 403", got)
	}
	if rec := call("weg-secret", http.MethodGet, list, ""); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "offerte") {
		t.Errorf("unknown memoryspace: %d %s, want 403", rec.Code, rec.Body)
	}
}
