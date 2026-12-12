package capture

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	long := "aB3" + strings.Repeat("x", 45) // lower, upper and digit, 48 chars
	cases := []struct{ name, in, want string }{
		{"private key", "voor\n-----BEGIN RSA PRIVATE KEY-----\nMIIabc\n-----END RSA PRIVATE KEY-----\nna", "voor\n[SLEUTEL]\nna"},
		{"private key without end", "-----BEGIN PRIVATE KEY-----\nMIIabc", "[SLEUTEL]"},
		{"api key", "key sk-ant-api03-abcdefghijklmnop1234 hier", "key [SLEUTEL] hier"},
		{"github token", "ghp_abcdefghijklmnopqrstuvwx", "[SLEUTEL]"},
		{"aws key id", "AKIAABCDEFGHIJKLMNOP", "[SLEUTEL]"},
		{"jwt", "t eyJhbGciOiJIUzI1.eyJzdWIiOiIxMjM0.SflKxwRJSMeKKF2QT4 e", "t [TOKEN] e"},
		{"bearer", "Authorization: Bearer abcdefghij0123456789xyz", "Authorization: Bearer [TOKEN]"},
		{"url password", "postgres://app:hunter2hunter2@db:5432/x", "postgres://app:[WACHTWOORD]@db:5432/x"},
		{"password assignment", "password=SuperSecret99", "password=[GEHEIM]"},
		{"quoted api key", `api_key: "abcdef12"`, `api_key: "[GEHEIM]"`},
		{"placeholder is left alone", "password=[SLEUTEL]", "password=[SLEUTEL]"},
		{"value containing separators", "token=ab:cd=ef12", "token=[GEHEIM]"},
		{"long random run", "id " + long + " ok", "id [REEKS] ok"},
		{"long lower-case run stays", "sha " + strings.Repeat("a1", 25), "sha " + strings.Repeat("a1", 25)},
		{"email", "mail bo@voorbeeld.nl graag", "mail [E-MAIL] graag"},
		{"phone mobile", "bel 06 12345678 nu", "bel [TELEFOON] nu"},
		{"phone international", "bel +31612345678.", "bel [TELEFOON]."},
		{"phone in a longer number stays", "ref 1006123456789 en 0612345678", "ref 1006123456789 en [TELEFOON]"},
		{"decimal after number stays", "0612345678.5", "0612345678.5"},
		{"plain prose is untouched", "Gewoon een zin over de planning van maandag.", "Gewoon een zin over de planning van maandag."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Redact(c.in); got != c.want {
				t.Errorf("Redact(%q)\n got %q\nwant %q", c.in, got, c.want)
			}
			if again := Redact(Redact(c.in)); again != Redact(c.in) {
				t.Errorf("not idempotent: %q then %q", Redact(c.in), again)
			}
		})
	}
}
