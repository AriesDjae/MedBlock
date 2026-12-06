package services

// P9: the in-memory stores are plain Go maps guarded by RWMutexes. The race detector needs cgo,
// which this project's Windows toolchain does not have, so the only signal of a missing lock
// is the runtime's own "concurrent map writes" / "concurrent map iteration and map write"
// fatal error. These tests hammer each store from many goroutines with fresh keys (so the map
// keeps growing) to make that check fire reliably when a lock is removed.

import (
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"

	"be/models"
	"be/utils"
)

const stressIters = 4000

func stressWorkers() int {
	if n := runtime.GOMAXPROCS(0) * 2; n > 8 {
		return n
	}
	return 8
}

// hammer runs fn(worker, i) from stressWorkers() goroutines that all start at once.
func hammer(t *testing.T, fn func(worker, i int)) {
	t.Helper()
	level := utils.Logger.GetLevel()
	utils.Logger.SetLevel(logrus.WarnLevel)
	t.Cleanup(func() { utils.Logger.SetLevel(level) })

	var wg sync.WaitGroup
	start := make(chan struct{})
	for w := 0; w < stressWorkers(); w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			<-start
			for i := 0; i < stressIters; i++ {
				fn(w, i)
			}
		}(w)
	}
	close(start)
	wg.Wait()
}

func stressWallet(w, i int) string {
	return fmt.Sprintf("0x%040x", w*stressIters+i)
}

func resetUserStoreForTest() {
	userStoreMu.Lock()
	userStore = make(map[string]models.User)
	userStoreMu.Unlock()
}

func TestUserStoreConcurrentWriters(t *testing.T) {
	resetUserStoreForTest()
	t.Cleanup(resetUserStoreForTest)
	hammer(t, func(w, i int) {
		wallet := stressWallet(w, i)
		if err := RegisterUser(models.User{Wallet: wallet, Role: "patient"}); err != nil {
			t.Errorf("RegisterUser(%s): %v", wallet, err)
			return
		}
		_, _ = GetUserByWallet(stressWallet(w, i/2))
	})
	userStoreMu.RLock()
	n := len(userStore)
	userStoreMu.RUnlock()
	if want := stressWorkers() * stressIters; n != want {
		t.Fatalf("userStore has %d users, want %d", n, want)
	}
}

func TestNonceStoreConcurrentWriters(t *testing.T) {
	t.Cleanup(func() {
		userNoncesMu.Lock()
		userNonces = make(map[string]nonceEntry)
		userNoncesMu.Unlock()
	})
	hammer(t, func(w, i int) {
		// a bounded key set per worker keeps SetNonce's prune loop cheap while still
		// interleaving map iteration, inserts and deletes across goroutines
		wallet := stressWallet(w, i%16)
		if i%3 == 2 {
			_ = SetNonce(wallet, "")
		} else if err := SetNonce(wallet, "nonce"); err != nil {
			t.Errorf("SetNonce(%s): %v", wallet, err)
			return
		}
		_, _ = GetNonce(wallet)
	})
}

func TestConsentStoreConcurrentWriters(t *testing.T) {
	ResetMedicalStoreForTest()
	t.Cleanup(ResetMedicalStoreForTest)
	doctor := "0x2222222222222222222222222222222222222222"
	hammer(t, func(w, i int) {
		patient := stressWallet(w, i)
		GrantDoctorConsent(patient, doctor)
		if !HasDoctorConsent(patient, doctor) {
			t.Errorf("consent for %s lost", patient)
		}
	})
}
