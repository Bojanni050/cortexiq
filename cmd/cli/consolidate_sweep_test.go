// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"strings"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/brain"
)

// A pass that only says how many groups changed leaves the question open of which
// names did. The detail lines answer it, with the names quoted so a spelling that
// holds a space or nothing at all cannot be misread.
func TestSweepDetailNamesTheGroups(t *testing.T) {
	rep := brain.SweepReport{
		Decidable: 3,
		Merged:    2,
		Facts:     4,
		Relations: 5,
		Failed:    1,
		Folded: []brain.SweepMerge{
			{Keep: "hermes", Folded: []string{"Hermes", "HERMES"}, Facts: 3, Relations: 2},
			{Keep: "cortexiq", Folded: []string{"CortexIQ "}, Facts: 1, Relations: 3},
		},
		Refused: []brain.SweepRefusal{
			{Keep: "zett", Folded: []string{"Zett"}, Error: "namespace locked"},
		},
	}

	want := "2 merged of 3 groups that needed no judgement; 4 facts and 5 relations rewritten; 1 refused"
	if got := sweepLine(rep); got != want {
		t.Errorf("summary:\n got %q\nwant %q", got, want)
	}

	lines := sweepDetail(rep)
	if len(lines) != 3 {
		t.Fatalf("one line per group, got %d: %q", len(lines), lines)
	}
	for i, want := range []string{
		`Clean-up sweep: folded "Hermes", "HERMES" into "hermes" (3 facts, 2 relations)`,
		`Clean-up sweep: folded "CortexIQ " into "cortexiq" (1 facts, 3 relations)`,
		`Clean-up sweep: could not fold "Zett" into "zett": namespace locked`,
	} {
		if lines[i] != want {
			t.Errorf("line %d:\n got %q\nwant %q", i, lines[i], want)
		}
	}
}

func TestSweepDetailSaysNothingWhenNothingHappened(t *testing.T) {
	if lines := sweepDetail(brain.SweepReport{}); len(lines) != 0 {
		t.Errorf("a pass with nothing to do logs no detail: %q", strings.Join(lines, "\n"))
	}
	if got := sweepLine(brain.SweepReport{}); got != "nothing to settle" {
		t.Errorf("summary of an empty pass = %q", got)
	}
}
