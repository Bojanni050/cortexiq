package brain

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// An identifier must match as one literal string. The tokenised keyword arm
// splits "src/api/file.ts:127" into words and matches any of them, so texts that
// merely mention "file", "ts" or "127" would come back too.
func TestIntegrationExactRecallMatchesLiterallyNewestFirst(t *testing.T) {
	e := newEnv(t, nil)
	base := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Second)
	at := func(i int) *time.Time { v := base.Add(time.Duration(i) * time.Hour); return &v }
	remember := func(content string, i int, tags ...string) int64 {
		t.Helper()
		id, err := e.b.RememberWith(e.ctx, e.ns, content, RememberOptions{OccurredAt: at(i), Tags: tags})
		if err != nil {
			t.Fatalf("remember %q: %v", content, err)
		}
		return id
	}

	old := remember("The crash came from src/api/file.ts:127 in the ledgerx handler.", 0, "bugfix")
	decoy := remember("Exactprobe moved the file to the ts folder and counted 127 users on the board.", 1)
	newest := remember("Exactprobe fixed SRC/API/FILE.TS:127 by guarding the null case.", 2)
	pct := remember("Exactprobe discount was 50% off, applied as a literal 50% string.", 2)

	// A fact must be found too, and sorted into the same timeline.
	fact := e.insertFact(t, "src/api/file.ts:127 is the ledgerx handler entry", nil)

	res, err := e.b.RecallWith(e.ctx, []string{e.ns}, "src/api/file.ts:127", 10, RecallOptions{Exact: true})
	if err != nil {
		t.Fatalf("exact recall: %v", err)
	}
	got := map[string]bool{}
	for _, r := range res {
		got[fmt.Sprintf("%s:%d", r.Type, r.ID)] = true
		if r.Match != "exact" {
			t.Fatalf("result %d match = %q, want exact", r.ID, r.Match)
		}
		if r.ID == decoy && r.Type == "episode" {
			t.Fatalf("the decoy episode %d matched an identifier it only shares words with", decoy)
		}
	}
	if !got[fmt.Sprintf("episode:%d", old)] || !got[fmt.Sprintf("episode:%d", newest)] || !got[fmt.Sprintf("fact:%d", fact)] {
		t.Fatalf("results = %v, want episodes %d and %d (case-insensitive) and fact %d", got, old, newest, fact)
	}
	if len(res) != 3 {
		t.Fatalf("got %d results, want exactly 3", len(res))
	}
	// The fact was recorded just now, so it leads; then the newer episode, then the older.
	if res[0].Type != "fact" || res[0].ID != fact || res[1].ID != newest || res[2].ID != old {
		t.Fatalf("order = %d, %d, %d; want fact %d, episode %d, episode %d (newest first)", res[0].ID, res[1].ID, res[2].ID, fact, newest, old)
	}

	// % and _ are plain characters here, not LIKE wildcards.
	res, err = e.b.RecallWith(e.ctx, []string{e.ns}, "50%", 10, RecallOptions{Exact: true, Types: []string{"episode"}})
	if err != nil || len(res) != 1 || res[0].ID != pct {
		t.Fatalf("recall of 50%% = %+v, %v; want only episode %d", res, err, pct)
	}
	// As a LIKE pattern "_%" would match every row; as literal text it occurs nowhere.
	res, err = e.b.RecallWith(e.ctx, []string{e.ns}, "_%", 10, RecallOptions{Exact: true, Types: []string{"episode"}})
	if err != nil {
		t.Fatalf("recall of _%%: %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("\"_%%\" matched %d episodes, want none: it must not act as a wildcard", len(res))
	}

	// Types, tags and the time window still narrow the result.
	res, _ = e.b.RecallWith(e.ctx, []string{e.ns}, "file.ts:127", 10, RecallOptions{Exact: true, Types: []string{"fact"}})
	if len(res) != 1 || res[0].ID != fact {
		t.Fatalf("types=fact = %+v, want only fact %d", res, fact)
	}
	res, _ = e.b.RecallWith(e.ctx, []string{e.ns}, "file.ts:127", 10, RecallOptions{Exact: true, Tags: []string{"bugfix"}})
	if len(res) != 1 || res[0].ID != old {
		t.Fatalf("tags=bugfix = %+v, want only episode %d", res, old)
	}
	// Episodes sit at base+0h, +1h and +2h; only +0h and +2h contain the identifier.
	from, to := base.Add(90*time.Minute), base.Add(150*time.Minute)
	res, _ = e.b.RecallWith(e.ctx, []string{e.ns}, "file.ts:127", 10, RecallOptions{Exact: true, Types: []string{"episode"}, From: &from, To: &to})
	if len(res) != 1 || res[0].ID != newest {
		t.Fatalf("window around +2h = %+v, want only episode %d", res, newest)
	}
	from, to = base.Add(30*time.Minute), base.Add(90*time.Minute)
	res, _ = e.b.RecallWith(e.ctx, []string{e.ns}, "file.ts:127", 10, RecallOptions{Exact: true, Types: []string{"episode"}, From: &from, To: &to})
	if len(res) != 0 {
		t.Fatalf("window around +1h returned %+v, want nothing (only the decoy sits there)", res)
	}
	res, _ = e.b.RecallWith(e.ctx, []string{e.ns}, "file.ts:127", 1, RecallOptions{Exact: true, Types: []string{"episode"}})
	if len(res) != 1 || res[0].ID != newest {
		t.Fatalf("limit 1 = %+v, want the newest episode %d", res, newest)
	}
}

func TestIntegrationExactRecallRefusesWhatItCannotDo(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.b.RememberWith(e.ctx, e.ns, "Exactprobe ticket CIQ-4412 was closed after the ledgerx change.", RememberOptions{}); err != nil {
		t.Fatal(err)
	}

	// Failures and goals have no literal arm; saying so beats an empty list that
	// looks like "nothing remembered".
	if _, err := e.b.RecallWith(e.ctx, []string{e.ns}, "CIQ-4412", 5, RecallOptions{Exact: true, Types: []string{"failure"}}); !errors.Is(err, ErrExactTypes) {
		t.Fatalf("exact with type failure = %v, want ErrExactTypes", err)
	}
	if _, err := e.b.RecallWith(e.ctx, []string{e.ns}, "x", 5, RecallOptions{Exact: true}); err == nil {
		t.Fatal("a one-character exact lookup was accepted")
	}
	if _, err := e.b.RecallWith(e.ctx, []string{e.ns}, "   ", 5, RecallOptions{Exact: true}); err == nil {
		t.Fatal("a blank exact lookup was accepted")
	}

	// Another namespace of the same memoryspace sees nothing.
	other := fmt.Sprintf("%s-other", e.ns)
	if _, err := e.b.CreateNamespace(e.ctx, other, other, ""); err != nil {
		t.Fatal(err)
	}
	res, err := e.b.RecallWith(e.ctx, []string{other}, "CIQ-4412", 5, RecallOptions{Exact: true})
	if err != nil || len(res) != 0 {
		t.Fatalf("exact lookup through a foreign namespace = %+v, %v; want nothing", res, err)
	}
	res, err = e.b.RecallWith(e.ctx, []string{e.ns}, "ciq-4412", 5, RecallOptions{Exact: true})
	if err != nil || len(res) != 1 {
		t.Fatalf("lower-case lookup = %+v, %v; want the one episode", res, err)
	}
}
