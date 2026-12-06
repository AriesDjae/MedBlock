package utils

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

// RegisterMessageMaxSkew is how far the timestamp in a registration message may be from server time.
const RegisterMessageMaxSkew = 5 * time.Minute

const registerMessagePrefix = "Medblock Register: "

var walletAddressPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// IsWalletAddress reports whether s looks like a 0x-prefixed 20-byte hex Ethereum address.
func IsWalletAddress(s string) bool {
	return walletAddressPattern.MatchString(strings.TrimSpace(s))
}

// ValidateRegisterMessage checks the signed registration message has the form
// "Medblock Register: <address> at <RFC3339 timestamp>", that <address> is the wallet
// recovered from the signature, and that the timestamp is fresh. This stops a signature
// collected for one purpose (or long ago) from being replayed to /api/register.
func ValidateRegisterMessage(message, recoveredWallet string, now time.Time) error {
	if !strings.HasPrefix(message, registerMessagePrefix) {
		return errors.New("register message has unexpected format")
	}
	rest := strings.TrimPrefix(message, registerMessagePrefix)
	addr, ts, found := strings.Cut(rest, " at ")
	if !found {
		return errors.New("register message has unexpected format")
	}
	if !IsWalletAddress(addr) || !strings.EqualFold(addr, recoveredWallet) {
		return errors.New("register message address does not match signer")
	}
	signedAt, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(ts))
	if err != nil {
		return errors.New("register message timestamp is invalid")
	}
	skew := now.Sub(signedAt)
	if skew < 0 {
		skew = -skew
	}
	if skew > RegisterMessageMaxSkew {
		return errors.New("register message timestamp is too old or in the future")
	}
	return nil
}
