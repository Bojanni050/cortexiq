// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"encoding/json"
	"testing"
)

// A source that already is a fact cannot be rewritten much. After the retry the
// copy is kept when it reads as a statement, and dropped without an error when it
// does not, so the episodes do not return every round.
func TestReasonStructuredCopiedSummary(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
	}{
		{"statement is kept", "Alex stopped using the old editor on April 20, 2026.", 1},
		{"first person is dropped", "I am currently testing the memory system.", 0},
		{"question is dropped", "Does the server run on port 8080?", 0},
	}
	for _, c := range cases {
		answer, _ := json.Marshal([]map[string]any{{"entity": "x", "property": "p", "value": "v", "summary": c.text}})
		srv := blockServer(t, string(answer), "stop")
		o, err := NewOpenAI(srv.URL, "k", "m", 8192, false)
		if err != nil {
			t.Fatal(err)
		}
		facts, err := o.ReasonStructured(context.Background(), []string{c.text}, "")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if len(facts) != c.want {
			t.Errorf("%s: %d facts, want %d", c.name, len(facts), c.want)
		}
	}
}
