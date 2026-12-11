package main

import (
	"strings"
	"testing"
)

func TestParseRecallDepth(t *testing.T) {
	for in, want := range map[string]string{
		"": recallDepthNormal, "normal": recallDepthNormal, " Deep ": recallDepthDeep, "DEEP": recallDepthDeep,
	} {
		got, err := parseRecallDepth(in)
		if err != nil || got != want {
			t.Fatalf("parseRecallDepth(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	// A typo must fail loudly, not return a shallow answer that looks thorough.
	if _, err := parseRecallDepth("deeper"); err == nil {
		t.Fatal("unknown depth was accepted")
	}
}

func TestDeepRecallLimit(t *testing.T) {
	for in, want := range map[int]int{0: 30, -5: 30, 1: 3, 10: 30, 33: 99, 34: 100, 100: 100, 500: 100} {
		if got := deepRecallLimit(in); got != want {
			t.Fatalf("deepRecallLimit(%d) = %d; want %d", in, got, want)
		}
	}
}

// render() swallows template errors and returns an empty string, so a typo in a
// define name would ship a tool with no description or an empty follow-up.
func TestRecallDeepPromptsRender(t *testing.T) {
	if strings.TrimSpace(render("recall_depth")) == "" {
		t.Fatal("recall_depth is empty")
	}
	follow := render("recall_deep_followup")
	for _, want := range []string{"Rephrase", "every candidate", "receipts", "occurred_at", "I don't have memory"} {
		if !strings.Contains(follow, want) {
			t.Fatalf("follow-up does not mention %q", want)
		}
	}
}

func TestZoomPromptsRender(t *testing.T) {
	desc := render("zoom_description")
	for _, want := range []string{"episode_id", "fact_id", "basis", "not a session", "not found"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("zoom_description does not mention %q", want)
		}
	}
	for _, name := range []string{"zoom_episode_id", "zoom_fact_id", "zoom_window"} {
		if strings.TrimSpace(render(name)) == "" {
			t.Fatalf("%s is empty", name)
		}
	}
}

func TestParseRecallMatch(t *testing.T) {
	for in, want := range map[string]string{
		"": recallMatchSemantic, "semantic": recallMatchSemantic, " Exact ": recallMatchExact, "EXACT": recallMatchExact,
	} {
		got, err := parseRecallMatch(in)
		if err != nil || got != want {
			t.Fatalf("parseRecallMatch(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	// A typo must fail loudly, not fall back to the fuzzy search the caller avoids.
	if _, err := parseRecallMatch("exakt"); err == nil {
		t.Fatal("unknown match was accepted")
	}
}

func TestRecallMatchPromptRenders(t *testing.T) {
	desc := render("recall_match")
	for _, want := range []string{"exact", "literal", "substring", "depth=deep"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("recall_match does not mention %q", want)
		}
	}
}
