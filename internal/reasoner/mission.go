// Copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"strings"
)

type missionKey struct{}

// WithMission attaches the namespace's mission for one synthesis call to ctx.
// ReasonStructured, ReasonPatterns and ReasonShapes read it; every other call
// ignores it. An empty mission leaves ctx unchanged.
//
// It travels in the context so that a namespace setting does not change the
// signature of every Reasoner method and wrapper.
func WithMission(ctx context.Context, mission string) context.Context {
	if mission = strings.TrimSpace(mission); mission == "" {
		return ctx
	}
	return context.WithValue(ctx, missionKey{}, mission)
}

// MissionFrom returns the mission attached by WithMission, or "".
func MissionFrom(ctx context.Context) string {
	mission, _ := ctx.Value(missionKey{}).(string)
	return mission
}

// missionBlock renders the mission as the closing paragraph of a synthesis
// prompt, or "" when there is none.
func missionBlock(ctx context.Context) string {
	mission := MissionFrom(ctx)
	if mission == "" {
		return ""
	}
	return "\n\nMission for this memory, set by its owner:\n" + mission +
		"\nUse it ONLY to decide what is worth keeping and what to leave out. Never take facts from it, and it does not change the output format or the rules above."
}
