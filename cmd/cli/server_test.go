package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/bootstrap"
)

func TestHTTPMetricsRequiresAuthWhenConfigured(t *testing.T) {
	tokens, err := auth.ParseSet("", "top-secret")
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	mux := newHTTPMux(&bootstrap.Context{Auth: tokens})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /metrics without token = %d, want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer top-secret")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics with token = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "# HELP") {
		t.Fatalf("metrics body does not look like a Prometheus exposition")
	}

	// Health probes stay open for container orchestrators and load balancers.
	for _, path := range []string{"/healthz", "/readyz"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s without token = %d, want 200", path, rec.Code)
		}
	}
}
