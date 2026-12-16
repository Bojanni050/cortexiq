package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/config"
	"github.com/Bojanni050/cortexiq/internal/db"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5"
)

func TestMaintenanceCommandsSkipBootstrap(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"memoryspace", "status"}, true},
		{[]string{"memoryspace", "upgrade", "--reindex"}, true},
		{[]string{"memoryspace", "list"}, false},
		{[]string{"memoryspace", "create", "status"}, false},
		{[]string{"recall", "memoryspace", "status"}, false},
		{[]string{"memoryspace"}, false},
	} {
		if got := isMaintenanceCmd(c.args); got != c.want {
			t.Errorf("%v: got %v, want %v", c.args, got, c.want)
		}
	}
}

// A memoryspace with a host is opened, inspected and dropped on that server, and
// never silently on the main one.
func TestMemoryspaceHostIntegration(t *testing.T) {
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
	main := fmt.Sprintf("cortexiq_hostit_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+main); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		for _, name := range []string{main + "_ms_ver", main} {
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
	cfg := &config.Config{StoreDSN: u.String(), EmbeddingModel: "test", VectorDim: 4}

	pool, err := db.Open(ctx, cfg.StoreDSN, "test", 4)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)
	store := memoryspace.NewStore(pool)
	if _, err := store.Create(ctx, "ver"); err != nil {
		t.Fatalf("create memoryspace: %v", err)
	}
	setHost := func(host string) {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE memoryspaces SET host = $1 WHERE name = 'ver'", host); err != nil {
			t.Fatalf("set host: %v", err)
		}
	}

	// Nothing listens on port 1: the database exists on the main server, so
	// anything that succeeds here ignored the host.
	setHost("127.0.0.1:1")
	var out strings.Builder
	if err := statusAll(ctx, &out, cfg.StoreDSN); err == nil || !strings.Contains(out.String(), "ERROR") {
		t.Fatalf("status with an unreachable host: %v\n%s", err, out.String())
	}
	if err := store.Delete(ctx, "ver"); err == nil {
		t.Fatal("delete with an unreachable host succeeded")
	}
	if m, err := store.Get(ctx, "ver"); err != nil || m.Host != "127.0.0.1:1" {
		t.Fatalf("after the failed delete: %+v, %v", m, err)
	}

	// The same server under an explicit address.
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	setHost(net.JoinHostPort(u.Hostname(), port))
	out.Reset()
	if err := upgradeAll(ctx, &out, cfg, false); err != nil {
		t.Fatalf("upgrade with a reachable host: %v\n%s", err, out.String())
	}
	if err := store.Delete(ctx, "ver"); err != nil {
		t.Fatalf("delete with a reachable host: %v", err)
	}
	var exists bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", main+"_ms_ver").Scan(&exists); err != nil || exists {
		t.Fatalf("database still there: %v, %v", exists, err)
	}
}

// One memoryspace that cannot be upgraded must be reported and must not stop the
// ones after it.
func TestMemoryspaceUpgradeAllIntegration(t *testing.T) {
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
	main := fmt.Sprintf("cortexiq_upit_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+main); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		for _, name := range []string{main + "_ms_kapot", main + "_ms_zen", main} {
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
	cfg := &config.Config{StoreDSN: u.String(), EmbeddingModel: "test", VectorDim: 4}

	pool, err := db.Open(ctx, cfg.StoreDSN, "test", 4)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)
	store := memoryspace.NewStore(pool)
	for _, name := range []string{"kapot", "zen"} {
		if _, err := store.Create(ctx, name); err != nil {
			t.Fatalf("create memoryspace %s: %v", name, err)
		}
	}
	if _, err := admin.Exec(ctx, "DROP DATABASE "+main+"_ms_kapot"); err != nil {
		t.Fatalf("break memoryspace: %v", err)
	}

	var out strings.Builder
	if err := statusAll(ctx, &out, cfg.StoreDSN); err == nil || !strings.Contains(err.Error(), "2 of 3") {
		t.Fatalf("status before: %v\n%s", err, out.String())
	}

	out.Reset()
	if err := upgradeAll(ctx, &out, cfg, false); err == nil || !strings.Contains(err.Error(), "1 of 3") {
		t.Fatalf("upgrade: %v\n%s", err, out.String())
	}

	if s, err := db.Inspect(ctx, cfg.StoreDSN, main+"_ms_zen"); err != nil || len(s.Problems()) != 0 {
		t.Fatalf("the memoryspace after the broken one: %+v, %v", s, err)
	}
}
