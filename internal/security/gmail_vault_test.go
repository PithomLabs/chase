package security

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
)

func TestGmailVaultRoundTripAndRotation(t *testing.T) {
	key1 := bytes.Repeat([]byte{0x11}, 32)
	key2 := bytes.Repeat([]byte{0x22}, 32)
	v1, err := NewGmailVault("v1", map[string][]byte{"v1": key1})
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("refresh-token-secret")
	ct, version, err := v1.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	if version != "v1" || bytes.Contains(ct, plain) {
		t.Fatalf("Encrypt version=%q ciphertext leaked plaintext", version)
	}
	got, err := v1.Decrypt(ct, version)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
	if _, err := v1.Decrypt(ct, "missing"); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Fatalf("unknown version err = %v", err)
	}

	v2, err := NewGmailVault("v2", map[string][]byte{"v1": key1, "v2": key2})
	if err != nil {
		t.Fatal(err)
	}
	rotated, newVersion, err := v2.Reencrypt(ct, version)
	if err != nil || newVersion != "v2" {
		t.Fatalf("Reencrypt = %q, %v", newVersion, err)
	}
	got, err = v2.Decrypt(rotated, "v2")
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("rotated Decrypt = %q, %v", got, err)
	}
	wrongKey, _ := NewGmailVault("v1", map[string][]byte{"v1": key2})
	if _, err := wrongKey.Decrypt(ct, "v1"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("wrong key err = %v, want ErrDecryptFailed", err)
	}
}

func TestParseKeyAndEncoding(t *testing.T) {
	raw := bytes.Repeat([]byte{0xab}, 32)
	for _, encoded := range []string{hex.EncodeToString(raw), base64.StdEncoding.EncodeToString(raw)} {
		got, err := ParseKey(encoded)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("ParseKey(%q) = %x, %v", encoded, got, err)
		}
	}
	if _, err := ParseKey("too-short"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("short key err = %v", err)
	}
	ct := []byte{1, 2, 3, 4}
	if got, err := DecodeCiphertext(EncodeCiphertext(ct)); err != nil || !bytes.Equal(got, ct) {
		t.Fatalf("ciphertext encoding roundtrip = %v, %v", got, err)
	}
}
