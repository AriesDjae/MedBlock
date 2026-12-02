package services

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func resetNoncesForTest(t *testing.T, limit int) {
	t.Helper()
	wipe := func() {
		userNoncesMu.Lock()
		userNonces = make(map[string]nonceEntry)
		userNoncesMu.Unlock()
	}
	wipe()
	prev := maxPendingNonces
	maxPendingNonces = limit
	t.Cleanup(func() { maxPendingNonces = prev; wipe() })
}

// /api/nonce is unauthenticated. Without a cap, requests for made-up wallets within one TTL grow
// the store (and the O(n) prune that runs on every request) without bound.
func TestSetNonceCapsPendingWallets(t *testing.T) {
	now := withFakeNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	resetNoncesForTest(t, 3)

	wallet := func(i int) string { return fmt.Sprintf("0x%040x", i+1) }
	for i := 0; i < 3; i++ {
		if err := SetNonce(wallet(i), "n"); err != nil {
			t.Fatalf("wallet %d under the cap: %v", i, err)
		}
	}
	if err := SetNonce(wallet(3), "n"); !errors.Is(err, ErrTooManyPendingNonces) {
		t.Fatalf("new wallet over the cap: want ErrTooManyPendingNonces, got %v", err)
	}
	if _, ok := GetNonce(wallet(3)); ok {
		t.Fatal("rejected wallet must not get a stored nonce")
	}

	// a wallet that is already pending can still refresh its nonce
	if err := SetNonce(wallet(0), "n2"); err != nil {
		t.Fatalf("refreshing an existing wallet must not be capped: %v", err)
	}

	// once the old nonces expire they are pruned and new wallets are accepted again
	*now = now.Add(NonceTTL + time.Second)
	if err := SetNonce(wallet(3), "n"); err != nil {
		t.Fatalf("after expiry the cap must free up: %v", err)
	}
}
