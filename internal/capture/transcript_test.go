package capture

import (
	"strings"
	"testing"
)

// A transcript shaped like Claude Code's: one record per content block, tool
// results in user records, harness text in the user's seat. Synthetic on purpose.
const sample = `{"type":"user","uuid":"u1","timestamp":"2026-12-12T10:00:00.000Z","message":{"role":"user","content":"Hoe laat is het?"}}
{"type":"assistant","uuid":"a1","message":{"id":"m1","content":[{"type":"thinking","thinking":"hmm"}]}}
{"type":"assistant","uuid":"a2","message":{"id":"m1","content":[{"type":"tool_use","name":"Bash","input":{}}]}}
{"type":"user","uuid":"t1","message":{"role":"user","content":[{"type":"tool_result","content":"geheim uitvoer"}]}}
{"type":"assistant","uuid":"a3","message":{"id":"m1","content":[{"type":"text","text":"Half vier."}]}}
{"type":"assistant","uuid":"a4","isSidechain":true,"message":{"content":[{"type":"text","text":"subagent praat"}]}}
{"type":"user","uuid":"m0","isMeta":true,"message":{"content":"meta injectie"}}
{"type":"user","uuid":"c1","message":{"content":"This session is being continued from a previous conversation. Samenvatting"}}
{"type":"user","uuid":"u2","timestamp":"2026-12-12T10:05:00.000Z","message":{"content":"<system-reminder>niet van mij</system-reminder>Dank je. Nog iets."}}
{"type":"assistant","uuid":"a5","message":{"content":[{"type":"text","text":"Graag."},{"type":"text","text":"Zeg het maar."}]}}
{"type":"user","uuid":"u3","origin":{"kind":"sdk"},"message":{"content":"van een script"}}
{"type":"user","uuid":"u4","origin":{"kind":"human"},"timestamp":"2026-12-12T10:07:00.000Z","message":{"content":[{"type":"text","text":"Via blokken"}]}}
{"type":"assistant","uuid":"a6","message":{"content":[{"type":"text","text":"Ontvangen."}]}}
{"type":"attachment","uuid":"q1","timestamp":"2026-12-12T10:09:00.000Z","attachment":{"type":"queued_command","commandMode":"prompt","origin":{"kind":"human"},"prompt":"Wachtrij-vraag"}}
{"type":"assistant","uuid":"a7","message":{"content":[{"type":"text","text":"Beantwoord."}]}}
{"type":"attachment","uuid":"q2","attachment":{"type":"queued_command","commandMode":"prompt","origin":{"kind":"task"},"prompt":"automatisch"}}
{"type":"user","uuid":"s1","message":{"content":"<command-name>/clear</command-name>"}}
{"type":"last-prompt","lastPrompt":"ruis"}
dit is geen json
`

func TestParseTurns(t *testing.T) {
	turns, skipped, err := ParseTurns(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1 (the line that is not JSON)", skipped)
	}
	want := []struct {
		id, user string
		answer   []string
	}{
		{"u1", "Hoe laat is het?", []string{"Half vier."}},
		{"u2", "Dank je. Nog iets.", []string{"Graag.\nZeg het maar."}},
		{"u4", "Via blokken", []string{"Ontvangen."}},
		{"q1", "Wachtrij-vraag", []string{"Beantwoord."}},
	}
	if len(turns) != len(want) {
		t.Fatalf("got %d turns %+v, want %d", len(turns), turns, len(want))
	}
	for i, w := range want {
		g := turns[i]
		if g.ID != w.id || g.User != w.user || strings.Join(g.Answer, "|") != strings.Join(w.answer, "|") {
			t.Errorf("turn %d = %+v, want %+v", i, g, w)
		}
	}
	if turns[0].At != "2026-12-12T10:00:00.000Z" {
		t.Errorf("At = %q", turns[0].At)
	}
}

func TestParseTurnsStripsInjectedMemory(t *testing.T) {
	// A user record that carries an injected memory block before the real
	// question: only the question may be captured.
	content := MemoryTagOpen + `\nUit mijn geheugen: oude feiten\n` + MemoryTagClose + `\nWat is de status?`
	line := `{"type":"user","uuid":"u9","timestamp":"2026-12-12T11:00:00.000Z","message":{"role":"user","content":"` + content + `"}}`
	turns, _, err := ParseTurns(strings.NewReader(line))
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) != 1 {
		t.Fatalf("got %d turns, want 1", len(turns))
	}
	if turns[0].User != "Wat is de status?" {
		t.Errorf("User = %q, want only the real question", turns[0].User)
	}
}

func TestParseTurnsKeepsAnswersAfterManyTurns(t *testing.T) {
	// Turns grows while answers attach; an answer must land on its own turn.
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString(`{"type":"user","uuid":"u` + string(rune('A'+i%26)) + string(rune('a'+i/26)) + `","message":{"content":"vraag"}}` + "\n")
		b.WriteString(`{"type":"assistant","message":{"content":[{"type":"text","text":"antwoord"}]}}` + "\n")
	}
	turns, _, err := ParseTurns(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) != 50 {
		t.Fatalf("turns = %d", len(turns))
	}
	for i, tr := range turns {
		if len(tr.Answer) != 1 {
			t.Fatalf("turn %d has %d answers, want 1", i, len(tr.Answer))
		}
	}
}

func TestParseTurnsHandlesVeryLongLines(t *testing.T) {
	huge := strings.Repeat("x", 3<<20) // a tool result bigger than a default scanner buffer
	in := `{"type":"user","uuid":"u1","message":{"content":"vraag"}}` + "\n" +
		`{"type":"user","uuid":"t","message":{"content":[{"type":"tool_result","content":"` + huge + `"}]}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"antwoord"}]}}` + "\n"
	turns, skipped, err := ParseTurns(strings.NewReader(in))
	if err != nil || skipped != 0 || len(turns) != 1 || len(turns[0].Answer) != 1 {
		t.Fatalf("turns=%+v skipped=%d err=%v", turns, skipped, err)
	}
}
