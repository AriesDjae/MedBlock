package services

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"be/config"
	"be/models"
	"be/utils"

	"cloud.google.com/go/firestore"
)

var (
	userStoreMu  sync.RWMutex
	userStore    map[string]models.User
	userNoncesMu sync.RWMutex
	userNonces   map[string]nonceEntry
)

type nonceEntry struct {
	value    string
	issuedAt time.Time
}

func init() {
	userStore = make(map[string]models.User)
	userNonces = make(map[string]nonceEntry)
}

func RegisterUser(u models.User) error {
	wallet := strings.ToLower(strings.TrimSpace(u.Wallet))
	if wallet == "" {
		return errors.New("wallet required")
	}
	u.Wallet = wallet

	// persist to firestore if available — use wallet as doc ID
	if config.FirestoreClient != nil {
		ctx := context.Background()
		docRef := config.FirestoreClient.Collection("users").Doc(wallet)
		_, err := docRef.Set(ctx, map[string]interface{}{
			"wallet":     wallet,
			"name":       u.Name,
			"role":       u.Role,
			"created_at": firestore.ServerTimestamp,
			"last_login": firestore.ServerTimestamp,
			"nonce":      "",
		})
		if err != nil {
			utils.Logger.WithField("wallet", wallet).WithField("error", err).Warn("failed to persist user to firestore; using in-memory store")
		} else {
			utils.Logger.WithField("wallet", wallet).Info("persisted user to firestore")
		}
	}

	userStoreMu.Lock()
	userStore[wallet] = u
	userStoreMu.Unlock()

	utils.Logger.WithField("wallet", wallet).Info("user registered (in-memory)")
	return nil
}

func GetUserByWallet(wallet string) (models.User, bool) {
	key := strings.ToLower(strings.TrimSpace(wallet))
	if key == "" {
		return models.User{}, false
	}

	// Try Firestore first if available
	if config.FirestoreClient != nil {
		ctx := context.Background()
		doc := config.FirestoreClient.Collection("users").Doc(key)
		snap, err := doc.Get(ctx)
		if err == nil && snap.Exists() {
			var data map[string]interface{}
			if err := snap.DataTo(&data); err == nil {
				var u models.User
				if v, ok := data["wallet"].(string); ok {
					u.Wallet = v
				}
				if v, ok := data["name"].(string); ok {
					u.Name = v
				}
				if v, ok := data["role"].(string); ok {
					u.Role = v
				}
				if v, ok := data["created_at"].(time.Time); ok {
					u.CreatedAt = v
				}
				return u, true
			}
		}
	}

	// Fallback to in-memory store
	userStoreMu.RLock()
	u, ok := userStore[key]
	userStoreMu.RUnlock()
	return u, ok
}

func UpdateLastLogin(wallet string) error {
	if config.FirestoreClient == nil {
		return nil
	}
	key := strings.ToLower(strings.TrimSpace(wallet))
	ctx := context.Background()
	doc := config.FirestoreClient.Collection("users").Doc(key)
	_, err := doc.Update(ctx, []firestore.Update{{Path: "last_login", Value: firestore.ServerTimestamp}})
	if err != nil {
		utils.Logger.WithField("wallet", key).WithField("error", err).Warn("failed to update last_login in firestore")
	}
	return err
}

// NonceTTL is how long a login nonce stays valid after it is issued.
const NonceTTL = 5 * time.Minute

// MaxPendingNonces caps how many unexpired login nonces are held in memory at once.
const MaxPendingNonces = 10000

// maxPendingNonces is MaxPendingNonces, overridable in tests.
var maxPendingNonces = MaxPendingNonces

// ErrTooManyPendingNonces means the nonce store is full; the caller should retry later.
var ErrTooManyPendingNonces = errors.New("too many pending login nonces")

// nowFunc is overridable in tests.
var nowFunc = time.Now

// IsRegistered reports whether the wallet belongs to a registered user with an assigned role.
// A Firestore document that only carries leftover fields (e.g. an old nonce) does not count.
func IsRegistered(wallet string) bool {
	u, ok := GetUserByWallet(wallet)
	return ok && strings.TrimSpace(u.Role) != ""
}

// SetNonce stores a single-use login nonce for a wallet in memory with an expiry.
// Nonces are deliberately not written to Firestore: /api/nonce is unauthenticated, and
// persisting it would create `users` documents for arbitrary wallet addresses.
// An empty nonce clears the entry.
func SetNonce(wallet string, nonce string) error {
	key := strings.ToLower(strings.TrimSpace(wallet))
	if key == "" {
		return errors.New("wallet required")
	}
	now := nowFunc()

	userNoncesMu.Lock()
	defer userNoncesMu.Unlock()
	// prune expired entries so unauthenticated nonce requests cannot grow the map without bound
	for k, v := range userNonces {
		if now.Sub(v.issuedAt) > NonceTTL {
			delete(userNonces, k)
		}
	}
	if nonce == "" {
		delete(userNonces, key)
		return nil
	}
	// pruning alone does not bound the map: within one TTL an attacker can still ask for a nonce
	// for any number of made-up wallets. Refuse new wallets once the cap is reached; a wallet that
	// already has a pending nonce can always refresh it.
	if _, exists := userNonces[key]; !exists && len(userNonces) >= maxPendingNonces {
		return ErrTooManyPendingNonces
	}
	userNonces[key] = nonceEntry{value: nonce, issuedAt: now}
	return nil
}

// GetNonce retrieves the stored nonce for a wallet. Expired nonces are treated as absent.
func GetNonce(wallet string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(wallet))
	if key == "" {
		return "", false
	}
	userNoncesMu.RLock()
	entry, ok := userNonces[key]
	userNoncesMu.RUnlock()
	if !ok || nowFunc().Sub(entry.issuedAt) > NonceTTL {
		return "", false
	}
	return entry.value, true
}

// ConsumeNonce removes the wallet's nonce so it cannot be used twice.
func ConsumeNonce(wallet string) {
	_ = SetNonce(wallet, "")
}

var (
	// ErrNonceMissing means no unexpired nonce exists for the wallet.
	ErrNonceMissing = errors.New("nonce missing or expired")
	// ErrNonceMismatch means a nonce exists but the signed message is not it.
	ErrNonceMismatch = errors.New("nonce mismatch")
)

// TakeNonce checks that message is the wallet's current unexpired nonce and deletes it,
// both under one lock. A separate GetNonce + ConsumeNonce would let two concurrent logins
// with the same signed nonce both pass the check before either deletes it.
// On mismatch the nonce is kept, so a malformed request cannot cancel a pending login.
func TakeNonce(wallet, message string) error {
	key := strings.ToLower(strings.TrimSpace(wallet))
	if key == "" {
		return ErrNonceMissing
	}
	userNoncesMu.Lock()
	defer userNoncesMu.Unlock()
	entry, ok := userNonces[key]
	if !ok || nowFunc().Sub(entry.issuedAt) > NonceTTL {
		delete(userNonces, key)
		return ErrNonceMissing
	}
	if entry.value != message {
		return ErrNonceMismatch
	}
	delete(userNonces, key)
	return nil
}

// SetMaxPendingNoncesForTest lowers the nonce cap and returns a function restoring it.
func SetMaxPendingNoncesForTest(n int) (restore func()) {
	userNoncesMu.Lock()
	prev := maxPendingNonces
	maxPendingNonces = n
	userNoncesMu.Unlock()
	return func() {
		userNoncesMu.Lock()
		maxPendingNonces = prev
		userNoncesMu.Unlock()
	}
}
