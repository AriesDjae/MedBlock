package utils

import (
	"encoding/hex"
	"strconv"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func TestVerifySignature_ShortAndInvalidInputsDoNotPanic(t *testing.T) {
	cases := []struct {
		name string
		sig  string
	}{
		{"empty", ""},
		{"single char", "0"},
		{"only prefix", "0x"},
		{"short hex", "0x1234"},
		{"64 bytes (128 hex)", "0x" + strings.Repeat("aa", 64)},
		{"66 bytes (132 hex)", "0x" + strings.Repeat("aa", 66)},
		{"non-hex 130 chars", "0x" + strings.Repeat("zz", 65)},
		{"invalid recovery id", "0x" + strings.Repeat("11", 64) + "00"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addr, err := VerifySignature("test-nonce-1234", tc.sig)
			if err == nil {
				t.Fatalf("expected error for %s, got address=%q", tc.name, addr)
			}
		})
	}
}

func TestVerifySignature_ValidSignature(t *testing.T) {
	priv, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	expectedAddr := strings.ToLower(crypto.PubkeyToAddress(priv.PublicKey).Hex())

	message := "nonce-9f8e7d6c5b4a"
	prefix := "\x19Ethereum Signed Message:\n" + strconv.Itoa(len(message))
	hash := crypto.Keccak256Hash([]byte(prefix + message))

	sig, err := crypto.Sign(hash.Bytes(), priv)
	if err != nil {
		t.Fatalf("failed to sign message: %v", err)
	}
	sig[64] += 27

	gotAddr, err := VerifySignature(message, "0x"+hex.EncodeToString(sig))
	if err != nil {
		t.Fatalf("unexpected error verifying valid signature: %v", err)
	}
	if gotAddr != expectedAddr {
		t.Fatalf("expected %s, got %s", expectedAddr, gotAddr)
	}
}
