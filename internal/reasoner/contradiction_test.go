package reasoner

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The values alone cannot tell two changes apart: two commit hashes look like a
// conflict until the sentences say what each one was for.
func TestReasonContradictionSendsBothFacts(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(chatCompletion(`{"classification": "compatible", "confidence": 0.9, "explanation": "two changes"}`)))
	}))
	defer srv.Close()

	o, err := NewOpenAI(srv.URL, "k", "m", 8192, false)
	if err != nil {
		t.Fatal(err)
	}
	facts := []string{"The artist-pages change is commit 6d6daab.", "The multiselect change is commit e5d9481."}
	got, err := o.ReasonContradiction(context.Background(), "MelodIQ", "commit",
		Statement{Value: "6d6daab", Content: facts[0], RecordedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)},
		Statement{Value: "e5d9481", Content: facts[1]})
	if err != nil {
		t.Fatal(err)
	}
	if got.Classification != ClassificationCompatible {
		t.Errorf("classification = %q, want compatible", got.Classification)
	}
	for _, want := range append(facts, "2026-12-01 09:00", "recorded unknown") {
		if !strings.Contains(body, want) {
			t.Errorf("request lacks fact %q", want)
		}
	}
}
