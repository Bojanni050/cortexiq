// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Only a refusal of the prompt is final. A 403 for another reason, such as a
// key that lost its rights, has to keep being retried.
func TestIsContentRefusal(t *testing.T) {
	cases := []struct {
		code string
		want bool
	}{
		{"content_policy_refused", true},
		{"content_filter", true},
		{"invalid_api_key", false},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"message":"refused","type":"permission_error","code":"` + c.code + `"}}`))
		}))
		o, err := NewOpenAI(srv.URL, "k", "m", 8192, false)
		if err != nil {
			t.Fatal(err)
		}
		_, err = o.ReasonStructured(context.Background(), []string{"some text"}, "")
		srv.Close()
		if err == nil || IsContentRefusal(err) != c.want {
			t.Errorf("%s: IsContentRefusal = %v for %v, want %v", c.code, IsContentRefusal(err), err, c.want)
		}
	}
}
