package services

import (
	"errors"
	"sync"
	"testing"
	"time"

	"be/models"
)

func withFakeNow(t *testing.T, start time.Time) *time.Time {
	t.Helper()
	current := start
	prev := nowFunc
	nowFunc = func() time.Time { return current }
	t.Cleanup(func() { nowFunc = prev })
	return &current
}

func TestNonceExpiresAfterTTL(t *testing.T) {
	now := withFakeNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	wallet := "0x3333333333333333333333333333333333333333"
	if err := SetNonce(wallet, "n-1"); err != nil {
		t.Fatal(err)
	}
	if got, ok := GetNonce(wallet); !ok || got != "n-1" {
		t.Fatalf("fresh nonce: got %q ok=%v", got, ok)
	}
	*now = now.Add(NonceTTL + time.Second)
	if _, ok := GetNonce(wallet); ok {
		t.Fatal("expired nonce must not be returned")
	}
}

func TestConsumeNonceIsSingleUse(t *testing.T) {
	withFakeNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	wallet := "0x4444444444444444444444444444444444444444"
	_ = SetNonce(wallet, "n-2")
	ConsumeNonce(wallet)
	if _, ok := GetNonce(wallet); ok {
		t.Fatal("consumed nonce must not be returned again")
	}
}

func TestSetNoncePrunesExpiredEntries(t *testing.T) {
	now := withFakeNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	_ = SetNonce("0x5555555555555555555555555555555555555555", "old")
	*now = now.Add(NonceTTL + time.Minute)
	_ = SetNonce("0x6666666666666666666666666666666666666666", "new")

	userNoncesMu.RLock()
	_, stillThere := userNonces["0x5555555555555555555555555555555555555555"]
	userNoncesMu.RUnlock()
	if stillThere {
		t.Fatal("expired nonce entry should be pruned on the next SetNonce")
	}
}

func TestIsRegisteredRequiresRole(t *testing.T) {
	withRole := "0x7777777777777777777777777777777777777777"
	noRole := "0x8888888888888888888888888888888888888888"
	_ = RegisterUser(models.User{Wallet: withRole, Role: "doctor"})
	_ = RegisterUser(models.User{Wallet: noRole, Role: ""})

	if !IsRegistered(withRole) {
		t.Error("user with role should count as registered")
	}
	if IsRegistered(noRole) {
		t.Error("user without role should not count as registered")
	}
	if IsRegistered("0x9999999999999999999999999999999999999999") {
		t.Error("unknown wallet should not count as registered")
	}
}

func TestTakeNonceSingleUseUnderConcurrency(t *testing.T) {
	withFakeNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	wallet := "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	_ = SetNonce(wallet, "n-race")

	const workers = 50
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if TakeNonce(wallet, "n-race") == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("nonce accepted %d times, want exactly 1", successes)
	}
}

func TestTakeNonceMismatchKeepsNonce(t *testing.T) {
	now := withFakeNow(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	wallet := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	_ = SetNonce(wallet, "n-keep")

	if err := TakeNonce(wallet, "wrong"); !errors.Is(err, ErrNonceMismatch) {
		t.Fatalf("wrong message: want ErrNonceMismatch, got %v", err)
	}
	if err := TakeNonce(wallet, "n-keep"); err != nil {
		t.Fatalf("correct message after mismatch: want nil, got %v", err)
	}
	if err := TakeNonce(wallet, "n-keep"); !errors.Is(err, ErrNonceMissing) {
		t.Fatalf("second use: want ErrNonceMissing, got %v", err)
	}

	_ = SetNonce(wallet, "n-old")
	*now = now.Add(NonceTTL + time.Second)
	if err := TakeNonce(wallet, "n-old"); !errors.Is(err, ErrNonceMissing) {
		t.Fatalf("expired nonce: want ErrNonceMissing, got %v", err)
	}
}
