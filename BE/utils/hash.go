package utils

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
)

// MedicalHashSaltBytes is the size of the random per-record salt mixed into HashMedicalRecord.
const MedicalHashSaltBytes = 32

// NewMedicalHashSalt returns a fresh random salt, hex encoded.
func NewMedicalHashSalt() (string, error) {
	b := make([]byte, MedicalHashSaltBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashMedicalRecord returns SHA-256 over a random per-record salt and the record fields.
//
// The hash is stored in Firestore next to the patient and doctor addresses. Without a salt, the
// only unknowns are the diagnosis and treatment, which come from a small vocabulary, so anyone
// who can read Firestore could recover them by hashing guesses. The salt is kept only inside the
// encrypted IPFS copy and the in-memory record, never in Firestore. Each field is length-prefixed
// so that moving characters between adjacent fields cannot produce the same hash.
func HashMedicalRecord(saltHex string, fields ...string) (string, error) {
	salt, err := hex.DecodeString(saltHex)
	if err != nil || len(salt) != MedicalHashSaltBytes {
		return "", errors.New("medical hash salt must be 32 bytes, hex encoded")
	}
	h := sha256.New()
	h.Write(salt)
	var n [8]byte
	for _, f := range fields {
		binary.BigEndian.PutUint64(n[:], uint64(len(f)))
		h.Write(n[:])
		h.Write([]byte(f))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
