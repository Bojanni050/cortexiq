package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import (
	"fmt"
	"strings"
	"testing"
)

func TestIntegrationAnnotateNamespaces(t *testing.T) {
	e := newEnv(t, nil)
	got := string(e.b.AnnotateNamespaces(e.ctx, []byte(fmt.Sprintf(`[{"namespace_id":%d}]`, e.nsID))))
	if !strings.Contains(got, fmt.Sprintf(`"namespace":%q`, e.ns)) {
		t.Fatalf("got %s, want the path %s", got, e.ns)
	}
}
