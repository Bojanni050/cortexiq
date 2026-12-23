package brain

import (
	"context"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/scope"
)

func TestRequireWrite(t *testing.T) {
	// System calls (background consolidation, decay) carry no principal.
	if err := requireWrite(context.Background()); err != nil {
		t.Fatalf("system call must be allowed to write: %v", err)
	}

	readWrite := scope.With(context.Background(), scope.Principal{Name: "rw"})
	if err := requireWrite(readWrite); err != nil {
		t.Fatalf("read-write token must be allowed to write: %v", err)
	}

	readOnly := scope.With(context.Background(), scope.Principal{Name: "ro", ReadOnly: true})
	if err := requireWrite(readOnly); err != ErrReadOnly {
		t.Fatalf("requireWrite(read-only) = %v, want ErrReadOnly", err)
	}

	// Guarded mutating methods must reject read-only principals before touching Postgres.
	var b Brain
	checks := map[string]error{
		"ForgetEpisode":          b.ForgetEpisode(readOnly, []string{"/"}, "x", "a"),
		"PurgeEpisode":           errOf(b.PurgeEpisode(readOnly, 1, PurgeOptions{})),
		"PurgeFact":              errOf(b.PurgeFact(readOnly, 1, PurgeOptions{})),
		"PurgeNamespace":         errOf(b.PurgeNamespace(readOnly, "/x", PurgeOptions{})),
		"RetractFact":            errOf(b.RetractFact(readOnly, 1, "r", "a")),
		"UpdateFactConfidence":   b.UpdateFactConfidence(readOnly, 1, 0.5),
		"CreateGoal":             errOf(b.CreateGoal(readOnly, 1, "g", nil, 1)),
		"CompleteGoal":           errOf(b.CompleteGoal(readOnly, 1, "done")),
		"AbandonGoal":            errOf(b.AbandonGoal(readOnly, 1, "bye")),
		"UpdateGoal":             errOf(b.UpdateGoal(readOnly, 1, "g", 1, "n")),
		"DeleteGoal":             b.DeleteGoal(readOnly, 1),
		"CreateHypothesis":       errOf(b.CreateHypothesis(readOnly, 1, "h", "p", 0.5, nil)),
		"UpdateHypothesisStatus": errOf(b.UpdateHypothesisStatus(readOnly, 1, "testing")),
		"ConfirmHypothesis":      errOf3(b.ConfirmHypothesis(readOnly, 1)),
		"ReopenHypothesis":       errOf(b.ReopenHypothesis(readOnly, 1, "reason")),
		"RejectHypothesis":       errOf(b.RejectHypothesis(readOnly, 1, "reason")),
		"RefineHypothesis":       errOf(b.RefineHypothesis(readOnly, 1, "h", "p", 0.5)),
		"ReviveHypothesis":       errOf(b.ReviveHypothesis(readOnly, 1, "reason")),
		"DeleteHypothesis":       b.DeleteHypothesis(readOnly, 1),
		"CreateFailure":          errOf(b.CreateFailure(readOnly, 1, "c", "r", "l", nil)),
		"DeleteFailure":          b.DeleteFailure(readOnly, 1),
		"CreateCausalLink":       errOf(b.CreateCausalLink(readOnly, 1, 1, 2, 0.5)),
		"DeleteCausalLink":       b.DeleteCausalLink(readOnly, 1),
		"ResolveContradiction":   b.ResolveContradiction(readOnly, 1, "fixed"),
		"UnresolveContradiction": b.UnresolveContradiction(readOnly, 1),
		"SetContext":             b.SetContext(readOnly, "/", "focus", time.Time{}),
		"ClearContext":           b.ClearContext(readOnly, "/"),
		"DeleteMentalModel":      b.DeleteMentalModel(readOnly, 1),
		"UpdateMentalModelTags":  errOf(b.UpdateMentalModelTags(readOnly, 1, nil)),
		"DedupeFacts(apply)":     errOf(b.DedupeFacts(readOnly, DedupeOptions{Apply: true, Threshold: 0.9})),
		"SweepCleanup":           errOf(b.SweepCleanup(readOnly, []string{"/"})),
		"EnqueueWrite":           errOf(b.EnqueueWrite(readOnly, WritePayload{})),
	}
	for name, err := range checks {
		if err != ErrReadOnly {
			t.Errorf("%s(read-only) = %v, want ErrReadOnly", name, err)
		}
	}
}

func errOf[T any](_ T, err error) error          { return err }
func errOf3[A, B any](_ A, _ B, err error) error { return err }
