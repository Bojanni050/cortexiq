// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"errors"
	"testing"
)

func TestSkipTermsAccumulateOverAncestors(t *testing.T) {
	paths := []string{"/", "/clients", "/clients/jansen"}
	merged := mergeOverrides(paths, map[string]map[string]any{
		"/":               {KeyRememberSkipTerms: "IBAN", KeyRecallHybrid: true},
		"/clients":        {KeyRememberSkipTerms: "  "},
		"/clients/jansen": {KeyRememberSkipTerms: "Familie De Vries", KeyRecallHybrid: false},
	})
	if got := merged[KeyRememberSkipTerms]; got != "IBAN\nFamilie De Vries" {
		t.Fatalf("skip terms = %q, want the parent's and the child's", got)
	}
	if got := merged[KeyRecallHybrid]; got != false {
		t.Fatalf("recall.hybrid = %v, want the nearest value to still win", got)
	}
}

func TestCheckSkipTerms(t *testing.T) {
	eff := &EffectiveNamespaceConfig{overrides: map[string]any{
		KeyRememberSkipTerms: "IBAN\r\n\n  Familie De Vries  ",
	}}
	tests := []struct {
		name    string
		content string
		tags    []string
		blocked bool
	}{
		{"no term", "Offerte verstuurd", nil, false},
		{"exact", "Het IBAN staat op de factuur", nil, true},
		{"other case", "mail van familie de vries", nil, true},
		{"in a tag", "Offerte verstuurd", []string{"iban"}, true},
		{"part of a term", "Familie Jansen belde", nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := eff.checkSkipTerms(tc.content, tc.tags)
			if errors.Is(err, ErrSkipTerm) != tc.blocked {
				t.Fatalf("err = %v, want blocked = %v", err, tc.blocked)
			}
			if tc.blocked && !errors.Is(err, ErrWriteFiltered) {
				t.Fatal("a skip-term refusal must count as a filtered write")
			}
		})
	}

	empty := &EffectiveNamespaceConfig{overrides: map[string]any{}}
	if err := empty.checkSkipTerms("IBAN", nil); err != nil {
		t.Fatalf("no list configured: err = %v, want nil", err)
	}
}

func TestIntegrationRememberHonorsSkipTerms(t *testing.T) {
	e := newEnv(t, nil)
	if err := e.b.SetNamespaceConfig(e.ctx, e.ns, map[string]any{
		KeyRememberSkipTerms: "Familie De Vries",
	}); err != nil {
		t.Fatalf("SetNamespaceConfig: %v", err)
	}
	child := e.ns + "/child"
	if _, err := e.b.CreateNamespace(e.ctx, child, "Child", ""); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	if err := e.b.SetNamespaceConfig(e.ctx, child, map[string]any{KeyRememberSkipTerms: "IBAN"}); err != nil {
		t.Fatalf("SetNamespaceConfig child: %v", err)
	}

	const parentHit = "De bruiloft van familie de vries is verplaatst naar juni"
	const childHit = "Het IBAN van de locatie is gewijzigd op de factuur"

	if _, err := e.b.Remember(e.ctx, e.ns, parentHit, nil); !errors.Is(err, ErrSkipTerm) {
		t.Fatalf("own term: err = %v, want ErrSkipTerm", err)
	}
	if _, err := e.b.Remember(e.ctx, child, parentHit, nil); !errors.Is(err, ErrSkipTerm) {
		t.Fatalf("inherited term next to an own list: err = %v, want ErrSkipTerm", err)
	}
	if _, _, err := e.b.AdmitWrite(e.ctx, child, childHit, DefaultImportance, nil); !errors.Is(err, ErrSkipTerm) {
		t.Fatalf("async admission: err = %v, want ErrSkipTerm before anything is queued", err)
	}
	if _, err := e.b.Remember(e.ctx, e.ns, childHit, nil); err != nil {
		t.Fatalf("a child's term must not apply to its parent: %v", err)
	}
}
