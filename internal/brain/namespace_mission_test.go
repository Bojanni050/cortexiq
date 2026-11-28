// Copyright (c) 2026 Bojan van der Heide
package brain

import (
	"slices"
	"strings"
	"testing"
)

func TestNamespaceConfigTextKeys(t *testing.T) {
	ok := map[string]any{KeyReflectDirectives: "Answer in Dutch.", KeyConsolidationFactMission: ""}
	if err := validateNamespaceConfigOverrides(ok); err != nil {
		t.Fatalf("valid text overrides: %v", err)
	}
	for name, bad := range map[string]any{
		"not a string": 1.0,
		"too long":     strings.Repeat("é", maxNamespaceConfigTextLength+1),
	} {
		if err := validateNamespaceConfigOverrides(map[string]any{KeyReflectMission: bad}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	eff := &EffectiveNamespaceConfig{overrides: map[string]any{KeyReflectMission: "  help with ops \n"}}
	if got := eff.text(KeyReflectMission); got != "help with ops" {
		t.Errorf("text = %q", got)
	}
	if got := eff.Effective()[KeyReflectDirectives]; got != "" {
		t.Errorf("unset text key = %#v, want an empty string", got)
	}
}

func TestGuidanceSuffixes(t *testing.T) {
	if missionSuffix("") != "" || directivesSuffix("") != "" {
		t.Error("nothing set must add nothing to the prompt")
	}
	if !strings.HasSuffix(missionSuffix("run ops"), "\nrun ops") {
		t.Errorf("mission = %q", missionSuffix("run ops"))
	}
	if !strings.HasSuffix(directivesSuffix("Answer in Dutch."), "\nAnswer in Dutch.") {
		t.Errorf("directives = %q", directivesSuffix("Answer in Dutch."))
	}
}

func TestIntegrationNamespaceMissionsAndDirectives(t *testing.T) {
	e := newEnv(t, nil)
	if err := e.b.SetNamespaceConfig(e.ctx, e.ns, map[string]any{
		KeyConsolidationFactMission: "keep deployment decisions",
		KeyReflectMission:           "support the on-call engineer",
		KeyReflectDirectives:        "Always answer in Dutch.",
	}); err != nil {
		t.Fatalf("SetNamespaceConfig: %v", err)
	}

	if _, err := e.b.Remember(e.ctx, e.ns, "the deployment pipeline moved to a blue-green rollout", nil); err != nil {
		t.Fatalf("Remember: %v", err)
	}
	if _, err := e.b.ConsolidateByID(e.ctx, e.nsID); err != nil {
		t.Fatalf("ConsolidateByID: %v", err)
	}
	if !slices.Contains(e.r.missions, "keep deployment decisions") {
		t.Errorf("fact extraction missions = %q", e.r.missions)
	}

	// A child namespace inherits both.
	inheriting := e.ns + "/child"
	if _, err := e.b.CreateNamespace(e.ctx, inheriting, "child", ""); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	if _, err := e.b.Reflect(e.ctx, "how do we deploy?", ReflectOptions{Namespaces: []string{inheriting}}); err != nil {
		t.Fatalf("Reflect: %v", err)
	}
	if !strings.Contains(e.r.chatSystem, "support the on-call engineer") ||
		!strings.HasSuffix(e.r.chatSystem, "Always answer in Dutch.") {
		t.Errorf("system prompt lacks the guidance: %q", e.r.chatSystem)
	}

	// An empty override switches the inherited directives off.
	child := e.ns + "/quiet"
	if _, err := e.b.CreateNamespace(e.ctx, child, "quiet", ""); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	if err := e.b.SetNamespaceConfig(e.ctx, child, map[string]any{KeyReflectDirectives: ""}); err != nil {
		t.Fatalf("SetNamespaceConfig(child): %v", err)
	}
	if _, err := e.b.Reflect(e.ctx, "how do we deploy?", ReflectOptions{Namespaces: []string{child}}); err != nil {
		t.Fatalf("Reflect(child): %v", err)
	}
	if strings.Contains(e.r.chatSystem, "Always answer in Dutch.") {
		t.Errorf("the empty override did not switch the directives off: %q", e.r.chatSystem)
	}
}
