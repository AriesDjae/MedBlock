package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestHashMedicalRecord_SaltedAndUnambiguous(t *testing.T) {
	s1, err := NewMedicalHashSalt()
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := NewMedicalHashSalt()
	if s1 == s2 || len(s1) != 2*MedicalHashSaltBytes {
		t.Fatalf("salts must be random and %d bytes", MedicalHashSaltBytes)
	}

	fields := []string{"0xpatient", "0xdoctor", "flu", "rest"}
	h1, err := HashMedicalRecord(s1, fields...)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := HashMedicalRecord(s1, fields...)
	if h1 != again {
		t.Fatal("same salt and fields must give the same hash (verifiable by whoever holds the salt)")
	}
	h2, _ := HashMedicalRecord(s2, fields...)
	if h1 == h2 {
		t.Fatal("same record with different salts must give different hashes")
	}

	// the old scheme: unsalted SHA-256 of the concatenated fields, which a dictionary attack reverses
	sum := sha256.Sum256([]byte(strings.Join(fields, "")))
	if h1 == hex.EncodeToString(sum[:]) {
		t.Fatal("hash must not equal the unsalted concatenation hash")
	}

	// moving a character across a field boundary must change the hash
	a, _ := HashMedicalRecord(s1, "ab", "c")
	b, _ := HashMedicalRecord(s1, "a", "bc")
	if a == b {
		t.Fatal("field boundaries must be part of the hash")
	}
}

func TestHashMedicalRecord_RejectsBadSalt(t *testing.T) {
	for _, salt := range []string{"", "zz", strings.Repeat("ab", 16)} {
		if _, err := HashMedicalRecord(salt, "x"); err == nil {
			t.Errorf("salt %q should be rejected", salt)
		}
	}
}
