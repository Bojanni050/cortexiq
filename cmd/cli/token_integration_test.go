package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/db"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
)

func TestOfflineTokenCommands(t *testing.T) {
	for _, c := range []struct {
		args    []string
		offline bool
	}{
		{[]string{"token", "new", "--name", "list"}, true},
		{[]string{"token", "--help"}, true},
		{[]string{"token", "create", "--name", "new"}, false},
		{[]string{"token", "list"}, false},
		{[]string{"token", "revoke", "3"}, false},
		{[]string{"recall", "token"}, false},
	} {
		if got := isOfflineTokenCmd(c.args); got != c.offline {
			t.Errorf("%v: offline = %v, want %v", c.args, got, c.offline)
		}
	}
}

// A stored token has to work the moment it is made and stop the moment it is
// revoked, on a server that was already running.
func TestStoredTokenIntegration(t *testing.T) {
	dsn := os.Getenv("CORTEXIQ_TEST_DSN")
	if dsn == "" {
		t.Skip("CORTEXIQ_TEST_DSN not set")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	main := fmt.Sprintf("cortexiq_tokit_%d", time.Now().UnixNano())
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
	pool, err := db.OpenDatabase(ctx, u.String(), main, "test", 4)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := memoryspace.NewStore(pool).Create(ctx, "prive"); err != nil {
		t.Fatalf("create memoryspace: %v", err)
	}

	set, err := auth.ParseSet("", "configured-secret")
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	store := auth.NewStore(pool)
	set.UseStore(store)

	var gotSpace string
	var gotReadOnly bool
	h := auth.Require(set, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, _ := set.Authenticate(r.Context(), r.Header.Get("Authorization")[len("Bearer "):])
		gotSpace, gotReadOnly = tok.Principal().Memoryspace, tok.Principal().ReadOnly
	}))
	status := func(secret string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+secret)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	secret, created, err := store.Create(ctx, "klant", "ro", []string{"prive"})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	if got := status(secret); got != http.StatusOK {
		t.Fatalf("new token: %d, want 200", got)
	}
	if gotSpace != "prive" || !gotReadOnly {
		t.Errorf("principal: memoryspace %q, read-only %v; want prive, true", gotSpace, gotReadOnly)
	}
	if got := status(secret + "x"); got != http.StatusUnauthorized {
		t.Errorf("wrong secret: %d, want 401", got)
	}

	// The default memoryspace is stored by name and read back as the default.
	own, _, err := store.Create(ctx, "eigen", "", nil)
	if err != nil {
		t.Fatalf("create default token: %v", err)
	}
	if got := status(own); got != http.StatusOK || gotSpace != "" || gotReadOnly {
		t.Errorf("default token: %d, memoryspace %q, read-only %v", got, gotSpace, gotReadOnly)
	}

	if err := store.Revoke(ctx, created.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if got := status(secret); got != http.StatusUnauthorized {
		t.Errorf("revoked token: %d, want 401", got)
	}
	if err := store.Revoke(ctx, created.ID); err == nil {
		t.Error("revoking twice must say so")
	}
	list, err := store.List(ctx)
	if err != nil || len(list) != 2 || list[0].RevokedAt == nil || list[1].RevokedAt != nil {
		t.Errorf("list: %+v, %v", list, err)
	}

	if _, _, err := store.Create(ctx, "x", "rw", []string{"bestaat-niet"}); err == nil {
		t.Error("a token for a memoryspace that does not exist was made")
	}

	// A database that is gone refuses stored tokens, not the configured one.
	pool.Close()
	if got := status(own); got != http.StatusUnauthorized {
		t.Errorf("stored token without a database: %d, want 401", got)
	}
	if got := status("configured-secret"); got != http.StatusOK {
		t.Errorf("configured token without a database: %d, want 200", got)
	}
}
