package brain

import (
	"errors"
	"testing"
)

// A rename is the only way to change a name by hand, so it must move the facts and
// both ends of the relations, and it must store the form the write side uses — storing
// what was typed would split the name again on the next episode.
func TestIntegrationRenameEntityRewritesFactsAndRelations(t *testing.T) {
	e := newEnv(t, nil)
	factID := e.insertFact(t, "the white-vision server runs varnish", nil)
	if _, err := e.b.pool.Exec(e.ctx, `UPDATE facts SET entity = 'Varnish (white-vision.nl server)' WHERE id = $1`, factID); err != nil {
		t.Fatal(err)
	}
	e.addEdge(t, "varnish", "runs_on", "Varnish (white-vision.nl server)", 0.9)
	e.addEdge(t, "Varnish (white-vision.nl server)", "serves", "white-vision.nl", 0.8)

	ns := []string{e.ns}
	dry, err := e.b.RenameEntity(e.ctx, ns, "Varnish (white-vision.nl server)", "Varnish White Vision", true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if e.liveEdges(t) != 2 {
		t.Fatalf("a dry run must change nothing, live edges = %d", e.liveEdges(t))
	}
	if dry.Facts != 1 || dry.Relations != 2 {
		t.Fatalf("dry run should count 1 fact and 2 relation ends, got %+v", dry)
	}
	if dry.To != "varnish white vision" || dry.Requested != "Varnish White Vision" {
		t.Fatalf("the new name is stored in the form the write side uses: %+v", dry)
	}

	real, err := e.b.RenameEntity(e.ctx, ns, "Varnish (white-vision.nl server)", "Varnish White Vision", false)
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if real.Facts != dry.Facts || real.Relations != dry.Relations {
		t.Fatalf("dry run %+v differs from real run %+v", dry, real)
	}

	var ent string
	if err := e.b.pool.QueryRow(e.ctx, `SELECT entity FROM facts WHERE id = $1`, factID).Scan(&ent); err != nil {
		t.Fatalf("read fact: %v", err)
	}
	if ent != "varnish white vision" {
		t.Fatalf("fact entity = %q, want %q", ent, "varnish white vision")
	}
	var n int
	if err := e.b.pool.QueryRow(e.ctx,
		`SELECT count(*) FROM relationships
		  WHERE namespace_id = $1 AND deleted_at IS NULL
		    AND (from_entity = $2 OR to_entity = $2)`, e.nsID, "varnish white vision").Scan(&n); err != nil {
		t.Fatalf("count renamed edges: %v", err)
	}
	if n != 2 {
		t.Fatalf("both ends of the relations should carry the new name, got %d", n)
	}
}

// The rail asks for a rename on one entity, so a name that is not in the memory must say
// so instead of silently doing nothing.
func TestIntegrationRenameEntityRejectsBadRequests(t *testing.T) {
	e := newEnv(t, nil)
	ns := []string{e.ns}

	cases := []struct {
		name     string
		from, to string
		want     error
	}{
		{"no entity", "", "something", ErrRenameInvalid},
		{"no new name", "gateway", "  ", ErrRenameInvalid},
		{"same name", "gateway", "gateway", ErrRenameInvalid},
		{"unknown entity", "gateway", "api-gateway", ErrEntityNotFound},
	}
	for _, c := range cases {
		if _, err := e.b.RenameEntity(e.ctx, ns, c.from, c.to, false); !errors.Is(err, c.want) {
			t.Errorf("%s: RenameEntity(%q, %q) = %v, want %v", c.name, c.from, c.to, err, c.want)
		}
	}
}
