// Package security holds CHASE's Core-only credential protection helpers.
package security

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

var (
	ErrInvalidKey        = errors.New("security: AES-256 key must be 32 bytes")
	ErrUnknownKeyVersion = errors.New("security: unknown key version")
	ErrDecryptFailed     = errors.New("security: credential decrypt failed")
)

// GmailVault encrypts per-customer Gmail refresh tokens with AES-256-GCM.
// Keys come from Core deployment configuration, never from the database.
type GmailVault struct {
	keys    map[string][]byte
	current string
	random  io.Reader
}

// NewGmailVault creates a vault with one or more key versions.
func NewGmailVault(current string, keys map[string][]byte) (*GmailVault, error) {
	if strings.TrimSpace(current) == "" {
		return nil, fmt.Errorf("%w: current key version required", ErrInvalidKey)
	}
	cp := make(map[string][]byte, len(keys))
	for version, key := range keys {
		if strings.TrimSpace(version) == "" {
			return nil, fmt.Errorf("%w: key version required", ErrInvalidKey)
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("%w: version %s has %d bytes", ErrInvalidKey, version, len(key))
		}
		cp[version] = append([]byte(nil), key...)
	}
	if _, ok := cp[current]; !ok {
		return nil, fmt.Errorf("%w: current version %s not in ring", ErrUnknownKeyVersion, current)
	}
	return &GmailVault{keys: cp, current: current, random: rand.Reader}, nil
}

// ParseKey accepts a base64 or hex 32-byte key from Core deployment config.
func ParseKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrInvalidKey
	}
	if len(raw) == 64 {
		if key, err := hex.DecodeString(raw); err == nil && len(key) == 32 {
			return key, nil
		}
	}
	if key, err := base64.StdEncoding.DecodeString(raw); err == nil && len(key) == 32 {
		return key, nil
	}
	return nil, ErrInvalidKey
}

func (v *GmailVault) CurrentVersion() string { return v.current }

// Encrypt binds ciphertext to the current key version and a fresh nonce.
func (v *GmailVault) Encrypt(plaintext []byte) (ciphertext []byte, keyVersion string, err error) {
	if len(plaintext) == 0 {
		return nil, "", fmt.Errorf("security: empty refresh token")
	}
	return v.encryptWith(v.current, plaintext)
}

func (v *GmailVault) encryptWith(version string, plaintext []byte) ([]byte, string, error) {
	key, ok := v.keys[version]
	if !ok {
		return nil, "", fmt.Errorf("%w: %s", ErrUnknownKeyVersion, version)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, "", ErrInvalidKey
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(v.random, nonce); err != nil {
		return nil, "", err
	}
	out := gcm.Seal(nonce, nonce, plaintext, []byte(version))
	out = append(out, []byte(nil)...)
	return out, version, nil
}

// Decrypt authenticates the ciphertext and key version. It never includes
// secret material in errors.
func (v *GmailVault) Decrypt(ciphertext []byte, keyVersion string) ([]byte, error) {
	key, ok := v.keys[keyVersion]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownKeyVersion, keyVersion)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	if len(ciphertext) < gcm.NonceSize() {
		return nil, ErrDecryptFailed
	}
	nonce, data := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, []byte(keyVersion))
	if err != nil {
		return nil, ErrDecryptFailed
	}
	return plain, nil
}

// Reencrypt rotates a stored token to the current key version.
func (v *GmailVault) Reencrypt(ciphertext []byte, oldVersion string) (newCiphertext []byte, newVersion string, err error) {
	plain, err := v.Decrypt(ciphertext, oldVersion)
	if err != nil {
		return nil, "", err
	}
	defer wipe(plain)
	return v.Encrypt(plain)
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// EncodeCiphertext stores binary ciphertext safely in text fields.
func EncodeCiphertext(c []byte) string { return base64.RawStdEncoding.EncodeToString(c) }

func DecodeCiphertext(s string) ([]byte, error) {
	return base64.RawStdEncoding.DecodeString(strings.TrimSpace(s))
}
