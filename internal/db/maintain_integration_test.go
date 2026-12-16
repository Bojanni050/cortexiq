package db

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestStatusProblems(t *testing.T) {
	current := func() Status {
		return Status{Schema: 7, SchemaWant: 7, Extensions: []ExtensionStatus{{"pg_textsearch", "1.6.1", "1.6.1"}}}
	}
	if got := current().Problems(); len(got) != 0 {
		t.Fatalf("up to date: %v", got)
	}

	s := current()
	s.Schema = 5
	s.Extensions[0].Installed = "1.5.1"
	s.InvalidIndexes = []string{"facts_content_bm25"}
	want := []string{
		"schema 5, this build expects 7",
		"pg_textsearch 1.5.1, server has 1.6.1",
		"index facts_content_bm25 is invalid",
	}
	if got := s.Problems(); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	s = current()
	s.Schema = 9
	s.Extensions[0].Available = ""
	want = []string{"schema 9 is newer than this build (7)", "pg_textsearch is not available on this server"}
	if got := s.Problems(); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMaintainIntegration(t *testing.T) {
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
	name := fmt.Sprintf("cortexiq_maintainit_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	})

	inspect := func() Status {
		t.Helper()
		s, err := Inspect(ctx, dsn, name)
		if err != nil {
			t.Fatalf("Inspect: %v", err)
		}
		return s
	}
	upgrade := func(reindex bool) []string {
		t.Helper()
		done, err := Upgrade(ctx, dsn, name, "test", 4, reindex)
		if err != nil {
			t.Fatalf("Upgrade: %v", err)
		}
		return done
	}

	// Looking at an empty database must not migrate it.
	if s := inspect(); s.Schema != 0 || len(s.Problems()) == 0 {
		t.Fatalf("empty database: %+v", s)
	}
	if s := inspect(); s.Schema != 0 {
		t.Fatalf("Inspect changed the schema: %+v", s)
	}

	if done := upgrade(false); len(done) == 0 {
		t.Fatal("first upgrade reported nothing")
	}
	if p := inspect().Problems(); len(p) != 0 {
		t.Fatalf("after upgrade: %v", p)
	}
	if done := upgrade(false); len(done) != 0 {
		t.Fatalf("second upgrade did %v, want nothing", done)
	}

	want := []string{"reindexed episodes_content_bm25", "reindexed facts_content_bm25"}
	if done := upgrade(true); !slices.Equal(done, want) {
		t.Fatalf("forced reindex: got %q, want %q", done, want)
	}

	conn, err := connectTo(ctx, dsn, name)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'facts_content_bm25'::regclass"); err != nil {
		t.Fatalf("invalidate index: %v", err)
	}
	if p := inspect().Problems(); !slices.Equal(p, []string{"index facts_content_bm25 is invalid"}) {
		t.Fatalf("with an invalid index: %v", p)
	}
	if done := upgrade(false); !slices.Equal(done, want[1:]) {
		t.Fatalf("repair: got %q, want %q", done, want[1:])
	}
	if p := inspect().Problems(); len(p) != 0 {
		t.Fatalf("after repair: %v", p)
	}
}
