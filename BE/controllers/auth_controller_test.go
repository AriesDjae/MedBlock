package controllers

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gin-gonic/gin"

	"be/models"
	"be/services"
)

// personalSign reproduces MetaMask personal_sign (EIP-191) so utils.VerifySignature accepts it.
func personalSign(t *testing.T, key *ecdsa.PrivateKey, message string) string {
	t.Helper()
	prefix := fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(message))
	hash := crypto.Keccak256Hash([]byte(prefix + message))
	sig, err := crypto.Sign(hash.Bytes(), key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	sig[64] += 27
	return "0x" + hex.EncodeToString(sig)
}

func newAuthRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/register", Register)
	r.POST("/api/nonce", RequestNonce)
	r.POST("/api/login", Login)
	return r
}

func doSigned(r *gin.Engine, path, message, signature string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if message != "" {
		req.Header.Set("X-Message", message)
		req.Header.Set("X-Signature", signature)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func registerMessage(addr string, at time.Time) string {
	return "Medblock Register: " + addr + " at " + at.UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func TestRegisterDoesNotOverwriteExistingDoctor(t *testing.T) {
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey).Hex()
	_ = services.RegisterUser(models.User{Wallet: addr, Role: "doctor"})

	r := newAuthRouter()
	msg := registerMessage(addr, time.Now())
	w := doSigned(r, "/api/register", msg, personalSign(t, key, msg), map[string]string{"name": "x"})
	if w.Code != http.StatusConflict {
		t.Fatalf("re-register: want 409, got %d (%s)", w.Code, w.Body.String())
	}
	if u, _ := services.GetUserByWallet(addr); u.Role != "doctor" {
		t.Fatalf("role was changed to %q", u.Role)
	}
}

func TestRegisterRejectsStaleOrForeignMessage(t *testing.T) {
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey).Hex()
	r := newAuthRouter()

	stale := registerMessage(addr, time.Now().Add(-10*time.Minute))
	if w := doSigned(r, "/api/register", stale, personalSign(t, key, stale), nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("stale message: want 401, got %d", w.Code)
	}
	legacy := "Medblock Authentication"
	if w := doSigned(r, "/api/register", legacy, personalSign(t, key, legacy), nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("legacy fixed message: want 401, got %d", w.Code)
	}

	fresh := registerMessage(addr, time.Now())
	if w := doSigned(r, "/api/register", fresh, personalSign(t, key, fresh), nil); w.Code != http.StatusOK {
		t.Fatalf("fresh message: want 200, got %d (%s)", w.Code, w.Body.String())
	}
}

func TestLoginNonceIsSingleUse(t *testing.T) {
	t.Setenv("JWT_SECRET", "unit-test-secret-32-chars-minimum!!")
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey).Hex()
	_ = services.RegisterUser(models.User{Wallet: addr, Role: "patient"})
	r := newAuthRouter()

	w := doSigned(r, "/api/nonce", "", "", map[string]string{"wallet": addr})
	if w.Code != http.StatusOK {
		t.Fatalf("nonce: %d %s", w.Code, w.Body.String())
	}
	var nr struct{ Nonce string }
	_ = json.Unmarshal(w.Body.Bytes(), &nr)
	sig := personalSign(t, key, nr.Nonce)

	if w := doSigned(r, "/api/login", nr.Nonce, sig, nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "token") {
		t.Fatalf("first login: want 200 with token, got %d %s", w.Code, w.Body.String())
	}
	if w := doSigned(r, "/api/login", nr.Nonce, sig, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("replayed login: want 401, got %d", w.Code)
	}
}

func TestRequestNonceRejectsInvalidWallet(t *testing.T) {
	r := newAuthRouter()
	if w := doSigned(r, "/api/nonce", "", "", map[string]string{"wallet": "not-a-wallet"}); w.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", w.Code)
	}
}
