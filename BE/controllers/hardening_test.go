package controllers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gin-gonic/gin"

	"be/services"
)

// When the nonce store is full, /api/nonce must refuse instead of returning a nonce it never
// stored (the client would sign it and then fail to log in with a misleading error).
func TestRequestNonceRefusesWhenStoreIsFull(t *testing.T) {
	restore := services.SetMaxPendingNoncesForTest(0)
	defer restore()

	addr := "0x" + strings.Repeat("ab", 20)
	w := doSigned(newAuthRouter(), "/api/nonce", "", "", map[string]string{"wallet": addr})
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %d (%s)", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "nonce\"") {
		t.Fatalf("no nonce may be returned when it was not stored: %s", w.Body.String())
	}
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("503 should carry Retry-After")
	}
}

func TestRegisterRejectsOverlongName(t *testing.T) {
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey).Hex()
	r := newAuthRouter()

	msg := registerMessage(addr, time.Now())
	long := strings.Repeat("é", MaxUserNameLength+1)
	if w := doSigned(r, "/api/register", msg, personalSign(t, key, msg), map[string]string{"name": long}); w.Code != http.StatusBadRequest {
		t.Fatalf("overlong name: want 400, got %d", w.Code)
	}
	if services.IsRegistered(addr) {
		t.Fatal("a rejected registration must not create the account")
	}

	// exactly the limit, counted in characters rather than bytes, is accepted
	ok := strings.Repeat("é", MaxUserNameLength)
	if w := doSigned(r, "/api/register", msg, personalSign(t, key, msg), map[string]string{"name": ok}); w.Code != http.StatusOK {
		t.Fatalf("name at the limit: want 200, got %d (%s)", w.Code, w.Body.String())
	}
}

func TestRegisterRejectsMalformedBody(t *testing.T) {
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey).Hex()
	msg := registerMessage(addr, time.Now())

	req := httptest.NewRequest(http.MethodPost, "/api/register", bytes.NewReader([]byte(`{"name":`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Message", msg)
	req.Header.Set("X-Signature", personalSign(t, key, msg))
	w := httptest.NewRecorder()
	newAuthRouter().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("malformed body: want 400, got %d", w.Code)
	}
	if services.IsRegistered(addr) {
		t.Fatal("malformed body must not register the wallet")
	}
}

func TestRegisterWithoutBodyStillWorks(t *testing.T) {
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey).Hex()
	msg := registerMessage(addr, time.Now())

	req := httptest.NewRequest(http.MethodPost, "/api/register", nil)
	req.Header.Set("X-Message", msg)
	req.Header.Set("X-Signature", personalSign(t, key, msg))
	w := httptest.NewRecorder()
	newAuthRouter().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("register without body: want 200, got %d (%s)", w.Code, w.Body.String())
	}
}

// Bind errors used to be returned verbatim, reflecting request content and Go type names.
func TestCreateMedicalRecordDoesNotEchoParserErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/medical-record", func(c *gin.Context) {
		c.Set("wallet_address", "0x"+strings.Repeat("cd", 20))
		c.Set("user_role", "doctor")
	}, CreateMedicalRecord)

	req := httptest.NewRequest(http.MethodPost, "/api/medical-record",
		strings.NewReader(`{"patient_address": 12345, "diagnosis": "<script>secret-marker</script>"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", w.Code)
	}
	body := w.Body.String()
	for _, leak := range []string{"models.MedicalRecord", "json:", "unmarshal", "secret-marker"} {
		if strings.Contains(body, leak) {
			t.Errorf("error response leaks %q: %s", leak, body)
		}
	}
}
