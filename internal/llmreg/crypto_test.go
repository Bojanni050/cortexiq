package llmreg

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestParseKey(t *testing.T) {
	raw := bytes.Repeat([]byte{0x42}, 32)

	if got, err := ParseKey("   "); err != nil || got != nil {
		t.Fatalf("empty ParseKey = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := ParseKey(hex.EncodeToString(raw)); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("hex ParseKey = (%v, %v), want 32-byte key", got, err)
	}
	if got, err := ParseKey(base64.StdEncoding.EncodeToString(raw)); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("std base64 ParseKey = (%v, %v), want 32-byte key", got, err)
	}
	if got, err := ParseKey(base64.RawURLEncoding.EncodeToString(raw)); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("raw url base64 ParseKey = (%v, %v), want 32-byte key", got, err)
	}
	for _, bad := range []string{"short", hex.EncodeToString(raw[:16]), strings.Repeat("z", 64)} {
		if _, err := ParseKey(bad); !errors.Is(err, ErrEncryptionKeyInvalid) {
			t.Errorf("ParseKey(%q) err = %v, want ErrEncryptionKeyInvalid", bad, err)
		}
	}
}

func TestEncryptDecryptSecret(t *testing.T) {
	key := bytes.Repeat([]byte{0x7a}, 32)
	other := bytes.Repeat([]byte{0x1b}, 32)

	// Empty stays empty so UpsertProvider's "keep stored key on empty update"
	// SQL branch continues to match.
	if got, err := encryptSecret(key, ""); err != nil || got != "" {
		t.Fatalf("encrypt empty = (%q, %v), want (\"\", nil)", got, err)
	}

	c1, err := encryptSecret(key, "sk-live-secret-1234")
	if err != nil {
		t.Fatalf("encryptSecret: %v", err)
	}
	c2, err := encryptSecret(key, "sk-live-secret-1234")
	if err != nil {
		t.Fatalf("encryptSecret second: %v", err)
	}
	if !strings.HasPrefix(c1, encryptedPrefix) {
		t.Fatalf("ciphertext %q missing %q prefix", c1, encryptedPrefix)
	}
	if c1 == c2 {
		t.Fatal("two encryptions of the same secret produced identical ciphertexts")
	}

	got, err := decryptSecret(key, c1)
	if err != nil || got != "sk-live-secret-1234" {
		t.Fatalf("decryptSecret = (%q, %v), want original secret", got, err)
	}

	// Legacy plaintext rows stay readable with or without a key configured.
	if got, err := decryptSecret(key, "sk-legacy-plain"); err != nil || got != "sk-legacy-plain" {
		t.Fatalf("legacy decrypt with key = (%q, %v)", got, err)
	}
	if got, err := decryptSecret(nil, "sk-legacy-plain"); err != nil || got != "sk-legacy-plain" {
		t.Fatalf("legacy decrypt without key = (%q, %v)", got, err)
	}

	if _, err := decryptSecret(nil, c1); !errors.Is(err, ErrEncryptionKeyRequired) {
		t.Fatalf("decrypt without key err = %v, want ErrEncryptionKeyRequired", err)
	}
	if _, err := decryptSecret(other, c1); err == nil {
		t.Fatal("decrypt with wrong key succeeded, want error")
	}
	if _, err := decryptSecret(key, encryptedPrefix+"not-valid-base64!!!"); err == nil {
		t.Fatal("decrypt of malformed base64 succeeded, want error")
	}
}

func TestNewStoreWithKeyValidation(t *testing.T) {
	if _, err := NewStoreWithKey(nil, []byte("too-short")); !errors.Is(err, ErrEncryptionKeyInvalid) {
		t.Fatalf("NewStoreWithKey short key err = %v, want ErrEncryptionKeyInvalid", err)
	}
	s, err := NewStoreWithKey(nil, bytes.Repeat([]byte{0x11}, 32))
	if err != nil || s == nil {
		t.Fatalf("NewStoreWithKey valid = (%v, %v)", s, err)
	}
}
