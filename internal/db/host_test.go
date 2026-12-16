package db

import "testing"

func TestForHost(t *testing.T) {
	const dsn = "postgres://cx:geheim@postgres:5432/cortexiq?sslmode=disable"
	for host, want := range map[string]string{
		"":                dsn,
		"db2.intern":      "postgres://cx:geheim@db2.intern:5432/cortexiq?sslmode=disable",
		"db2.intern:6432": "postgres://cx:geheim@db2.intern:6432/cortexiq?sslmode=disable",
		"10.0.0.7":        "postgres://cx:geheim@10.0.0.7:5432/cortexiq?sslmode=disable",
	} {
		if got, err := ForHost(dsn, host); err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", host, got, err, want)
		}
	}

	for _, host := range []string{"db2/other", "evil@db2", "db2?sslmode=disable", ":6432", "a b"} {
		if got, err := ForHost(dsn, host); err == nil {
			t.Errorf("%q: accepted as %q", host, got)
		}
	}

	if _, err := ForHost("host=postgres dbname=cortexiq", "db2"); err == nil {
		t.Error("a keyword/value DSN was accepted")
	}
}
