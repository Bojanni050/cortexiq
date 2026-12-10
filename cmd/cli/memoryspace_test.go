package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
)

func TestTokenCarriesItsMemoryspace(t *testing.T) {
	set, err := auth.ParseSet(`[
		{"name": "plain", "token": "a"},
		{"name": "named-default", "token": "b", "memoryspace": "default"},
		{"name": "private", "token": "c", "memoryspace": "prive", "scope": "ro"}
	]`, "")
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	for secret, want := range map[string]string{"a": "", "b": "", "c": "prive"} {
		tok, ok := set.Authenticate(context.Background(), secret)
		if !ok || tok.Principal().Memoryspace != want {
			t.Errorf("token %q: memoryspace %q (found %v), want %q", secret, tok.Principal().Memoryspace, ok, want)
		}
	}
	if _, err := auth.ParseSet(`[{"name": "x", "token": "x", "memoryspace": "No Spaces"}]`, ""); err == nil {
		t.Error("an unusable memoryspace name must stop start-up")
	}
}

// A dashboard process scrapes the other one with the first token it has. One
// that belongs to another memoryspace would be refused there.
func TestMetricsSecretComesFromTheDefaultMemoryspace(t *testing.T) {
	set, err := auth.ParseSet(`[
		{"name": "private", "token": "c", "memoryspace": "prive"},
		{"name": "plain", "token": "a"}
	]`, "")
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	if secret, ok := set.Secret(); !ok || secret != "a" {
		t.Errorf("Secret() = %q, %v; want the default memoryspace's token", secret, ok)
	}
}

func TestSharedEndpointsAreRefusedOutsideTheDefaultMemoryspace(t *testing.T) {
	reached := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := withoutShared(reached)
	for path, want := range map[string]int{
		"/api/v1/providers":        http.StatusForbidden,
		"/api/v1/providers/openai": http.StatusForbidden,
		"/api/v1/models":           http.StatusForbidden,
		"/api/v1/prices/some":      http.StatusForbidden,
		"/api/v1/metrics":          http.StatusForbidden,
		"/metrics":                 http.StatusForbidden,
		"/api/v1/episodes":         http.StatusOK,
		"/api/v1/mental-models":    http.StatusOK,
		"/mcp":                     http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}

func TestMemoryspaceNames(t *testing.T) {
	for _, ok := range []string{"werk", "prive", "klant-12"} {
		if got, err := memoryspace.Normalize(ok); err != nil || got != ok {
			t.Errorf("Normalize(%q) = %q, %v", ok, got, err)
		}
	}
	for _, bad := range []string{"Werk", "1werk", "a b", `x"; drop database y; --`, "abcdefghijklmnopqrstuvwxyz12345"} {
		if _, err := memoryspace.Normalize(bad); err == nil {
			t.Errorf("Normalize(%q) was accepted", bad)
		}
	}
}
