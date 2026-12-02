package utils

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestLoadEncryptionKey_Validation(t *testing.T) {
	t.Run("missing key fails", func(t *testing.T) {
		t.Setenv("ENCRYPTION_KEY", "")
		if _, err := LoadEncryptionKey(); err == nil {
			t.Fatalf("expected error when ENCRYPTION_KEY is empty")
		}
	})

	t.Run("invalid base64 fails", func(t *testing.T) {
		t.Setenv("ENCRYPTION_KEY", "not-valid-base64!!!")
		if _, err := LoadEncryptionKey(); err == nil {
			t.Fatalf("expected error for invalid base64")
		}
	})

	t.Run("wrong key length fails", func(t *testing.T) {
		t.Setenv("ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 16)))
		if _, err := LoadEncryptionKey(); err == nil {
			t.Fatalf("expected error for 16-byte key")
		}
	})

	t.Run("valid 32-byte base64 key succeeds", func(t *testing.T) {
		raw := bytes.Repeat([]byte{0x42}, 32)
		t.Setenv("ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(raw))
		key, err := LoadEncryptionKey()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(key) != 32 {
			t.Fatalf("expected 32 bytes, got %d", len(key))
		}
	})
}

func TestEncryptDecryptAES_RoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{0x2a}, 32)
	plaintext := []byte(`{"diagnosis":"flu","treatment":"rest"}`)

	ct1, err := EncryptAES(plaintext, key)
	if err != nil {
		t.Fatalf("EncryptAES failed: %v", err)
	}
	ct2, err := EncryptAES(plaintext, key)
	if err != nil {
		t.Fatalf("second EncryptAES failed: %v", err)
	}
	if bytes.Equal(ct1, ct2) {
		t.Fatalf("expected unique random nonces per encryption")
	}

	out, err := DecryptAES(ct1, key)
	if err != nil {
		t.Fatalf("DecryptAES failed: %v", err)
	}
	if !bytes.Equal(out, plaintext) {
		t.Fatalf("round-trip mismatch: got %q", string(out))
	}
}
