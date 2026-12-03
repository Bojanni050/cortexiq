package llmreg

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const encryptedPrefix = "enc:v1:"

var (
	// ErrEncryptionKeyInvalid reports a malformed CORTEXIQ_ENCRYPTION_KEY.
	ErrEncryptionKeyInvalid = errors.New("llmreg: encryption key must be 32 bytes (64 hex chars or 32-byte base64)")
	// ErrEncryptionKeyRequired reports an encrypted provider key read without a configured key.
	ErrEncryptionKeyRequired = errors.New("llmreg: encrypted provider key requires CORTEXIQ_ENCRYPTION_KEY")
)

// ParseKey decodes an optional 32-byte AES-256 key from hex or base64.
// An empty string disables encryption and returns nil, nil.
func ParseKey(spec string) ([]byte, error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return nil, nil
	}
	if len(s) == 64 {
		if raw, err := hex.DecodeString(s); err == nil {
			return raw, nil
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if raw, err := enc.DecodeString(s); err == nil && len(raw) == 32 {
			return raw, nil
		}
	}
	return nil, ErrEncryptionKeyInvalid
}

func encryptSecret(key []byte, plaintext string) (string, error) {
	if plaintext == "" || len(key) == 0 {
		return plaintext, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("encrypt secret: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("encrypt secret: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("encrypt secret: nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encryptedPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptSecret(key []byte, stored string) (string, error) {
	if !strings.HasPrefix(stored, encryptedPrefix) {
		// Legacy plaintext row: keep readable without requiring a migration.
		return stored, nil
	}
	if len(key) == 0 {
		return "", ErrEncryptionKeyRequired
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encryptedPrefix))
	if err != nil {
		return "", fmt.Errorf("decrypt secret: decode: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("decrypt secret: truncated ciphertext")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	return string(plain), nil
}
