// Copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"strings"
	"testing"
)

func TestMissionBlock(t *testing.T) {
	ctx := context.Background()
	if got := missionBlock(ctx); got != "" {
		t.Errorf("without a mission = %q", got)
	}
	if got := missionBlock(WithMission(ctx, "  \n ")); got != "" {
		t.Errorf("blank mission = %q", got)
	}
	got := missionBlock(WithMission(ctx, " Keep deployment decisions. "))
	if !strings.Contains(got, "\nKeep deployment decisions.\n") || !strings.Contains(got, "Never take facts from it") {
		t.Errorf("mission block = %q", got)
	}
}
