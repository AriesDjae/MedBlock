package utils

import (
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
)

func VerifySignature(message, signature string) (string, error) {
	sigHex := strings.TrimSpace(signature)
	sigHex = strings.TrimPrefix(sigHex, "0x")
	sigHex = strings.TrimPrefix(sigHex, "0X")

	if len(sigHex) != 130 {
		return "", errors.New("invalid signature length: expected 130 hex characters (65 bytes)")
	}

	sig, err := hex.DecodeString(sigHex)
	if err != nil {
		return "", err
	}

	if len(sig) != 65 {
		return "", errors.New("invalid signature byte length: expected 65 bytes")
	}

	if sig[64] != 27 && sig[64] != 28 {
		return "", errors.New("invalid signature recovery id")
	}

	sig[64] -= 27

	prefix := "\x19Ethereum Signed Message:\n" + strconv.Itoa(len(message))
	msg := crypto.Keccak256Hash([]byte(prefix + message))

	pubKey, err := crypto.SigToPub(msg.Bytes(), sig)
	if err != nil {
		return "", err
	}

	address := crypto.PubkeyToAddress(*pubKey)
	return strings.ToLower(address.Hex()), nil
}
