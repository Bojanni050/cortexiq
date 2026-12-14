package brain

import (
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

func TestContradictionOutcome(t *testing.T) {
	then := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	later := then.Add(48 * time.Hour)
	for _, tc := range []struct {
		name         string
		class        reasoner.ContradictionClassification
		conf         float32
		older, newer time.Time
		want         contradictionAction
	}{
		{"newer state", reasoner.ClassificationReplacement, 0.75, then, later, outcomeSupersede},
		{"same moment needs certainty", reasoner.ClassificationReplacement, 0.75, then, then, outcomeAsk},
		{"certain", reasoner.ClassificationReplacement, 0.95, then, then, outcomeSupersede},
		{"doubt", reasoner.ClassificationReplacement, 0.5, then, later, outcomeAsk},
		{"conflict", reasoner.ClassificationContradiction, 0.99, then, later, outcomeAsk},
		{"history", reasoner.ClassificationCompatible, 0.9, then, later, outcomeNothing},
	} {
		got := contradictionOutcome(&reasoner.ContradictionResult{Classification: tc.class, Confidence: tc.conf}, tc.older, tc.newer)
		if got != tc.want {
			t.Errorf("%s: outcome %d, want %d", tc.name, got, tc.want)
		}
	}
}
