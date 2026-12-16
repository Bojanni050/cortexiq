package main

import (
	"context"
	"fmt"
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
