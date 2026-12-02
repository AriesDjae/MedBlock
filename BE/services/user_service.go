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
	userNonces   map[string]string
)

func init() {
	userStore = make(map[string]models.User)
	userNonces = make(map[string]string)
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

// SetNonce stores a login nonce for a wallet (in Firestore and in-memory fallback)
func SetNonce(wallet string, nonce string) error {
	key := strings.ToLower(strings.TrimSpace(wallet))
	if key == "" {
		return errors.New("wallet required")
	}
	if config.FirestoreClient != nil {
		ctx := context.Background()
		doc := config.FirestoreClient.Collection("users").Doc(key)
		_, err := doc.Set(ctx, map[string]interface{}{"nonce": nonce}, firestore.MergeAll)
		if err != nil {
			utils.Logger.WithField("wallet", key).WithField("error", err).Warn("failed to set nonce in firestore; using in-memory")
		}
	}

	userNoncesMu.Lock()
	userNonces[key] = nonce
	userNoncesMu.Unlock()
	return nil
}

// GetNonce retrieves the stored nonce for a wallet
func GetNonce(wallet string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(wallet))
	if key == "" {
		return "", false
	}
	if config.FirestoreClient != nil {
		ctx := context.Background()
		doc := config.FirestoreClient.Collection("users").Doc(key)
		snap, err := doc.Get(ctx)
		if err == nil && snap.Exists() {
			data := snap.Data()
			if v, ok := data["nonce"].(string); ok {
				return v, true
			}
		}
	}

	userNoncesMu.RLock()
	n, ok := userNonces[key]
	userNoncesMu.RUnlock()
	if ok {
		return n, true
	}
	return "", false
}
