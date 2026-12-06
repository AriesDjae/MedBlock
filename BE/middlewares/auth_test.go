package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func makeTestJWT(t *testing.T, secret string, method jwt.SigningMethod, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, claims)
	signed, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("failed to sign test JWT: %v", err)
	}
	return signed
}

func TestJWTAuthMiddleware_MissingHeader(t *testing.T) {
	t.Setenv("JWT_SECRET", "unit-test-secret-32-chars-minimum!!")

	r := gin.New()
	r.GET("/protected", JWTAuthMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestJWTAuthMiddleware_ExpiredToken(t *testing.T) {
	secret := "unit-test-secret-32-chars-minimum!!"
	t.Setenv("JWT_SECRET", secret)

	token := makeTestJWT(t, secret, jwt.SigningMethodHS256, jwt.MapClaims{
		"wallet": "0xAbCdEf0123456789012345678901234567890123",
		"role":   "doctor",
		"exp":    time.Now().Add(-1 * time.Hour).Unix(),
	})

	r := gin.New()
	r.GET("/protected", JWTAuthMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired token, got %d", w.Code)
	}
}

func TestJWTAuthMiddleware_WrongAlgorithmRejected(t *testing.T) {
	secret := "unit-test-secret-32-chars-minimum!!"
	t.Setenv("JWT_SECRET", secret)

	token := makeTestJWT(t, secret, jwt.SigningMethodHS512, jwt.MapClaims{
		"wallet": "0xAbCdEf0123456789012345678901234567890123",
		"role":   "doctor",
		"exp":    time.Now().Add(1 * time.Hour).Unix(),
	})

	r := gin.New()
	r.GET("/protected", JWTAuthMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for non-HS256 token, got %d", w.Code)
	}
}

func TestJWTAuthMiddleware_NoDefaultSecretFallback(t *testing.T) {
	t.Setenv("JWT_SECRET", "")

	token := makeTestJWT(t, "dev_secret_change_me", jwt.SigningMethodHS256, jwt.MapClaims{
		"wallet": "0xAbCdEf0123456789012345678901234567890123",
		"role":   "doctor",
		"exp":    time.Now().Add(1 * time.Hour).Unix(),
	})

	r := gin.New()
	r.GET("/protected", JWTAuthMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when JWT_SECRET is empty, got %d", w.Code)
	}
}

func TestJWTAuthMiddleware_ValidTokenAndRequireRole(t *testing.T) {
	secret := "unit-test-secret-32-chars-minimum!!"
	t.Setenv("JWT_SECRET", secret)

	doctorToken := makeTestJWT(t, secret, jwt.SigningMethodHS256, jwt.MapClaims{
		"wallet": "0xAbCdEf0123456789012345678901234567890123",
		"role":   "doctor",
		"exp":    time.Now().Add(1 * time.Hour).Unix(),
	})
	patientToken := makeTestJWT(t, secret, jwt.SigningMethodHS256, jwt.MapClaims{
		"wallet": "0x1111111111111111111111111111111111111111",
		"role":   "patient",
		"exp":    time.Now().Add(1 * time.Hour).Unix(),
	})

	r := gin.New()
	var gotWallet, gotRole string
	r.POST("/doctor-only", JWTAuthMiddleware(), RequireRole("doctor"), func(c *gin.Context) {
		gotWallet = c.GetString("wallet_address")
		gotRole = c.GetString("user_role")
		c.Status(http.StatusOK)
	})

	// Doctor succeeds
	req1 := httptest.NewRequest(http.MethodPost, "/doctor-only", nil)
	req1.Header.Set("Authorization", "Bearer "+doctorToken)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 for doctor, got %d", w1.Code)
	}
	if gotWallet != "0xabcdef0123456789012345678901234567890123" || gotRole != "doctor" {
		t.Fatalf("unexpected context values: wallet=%q role=%q", gotWallet, gotRole)
	}

	// Patient is forbidden
	req2 := httptest.NewRequest(http.MethodPost, "/doctor-only", nil)
	req2.Header.Set("Authorization", "Bearer "+patientToken)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for patient on doctor-only route, got %d", w2.Code)
	}
}

// A token without exp would never expire, so a leaked token would work forever.
// The control case (same claims plus exp) proves the 401 comes from the missing exp alone.
func TestJWTAuthMiddleware_TokenWithoutExpRejected(t *testing.T) {
	secret := "unit-test-secret-32-chars-minimum!!"
	t.Setenv("JWT_SECRET", secret)

	r := gin.New()
	r.GET("/protected", JWTAuthMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	call := func(claims jwt.MapClaims) int {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+makeTestJWT(t, secret, jwt.SigningMethodHS256, claims))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	base := jwt.MapClaims{"wallet": "0xAbCdEf0123456789012345678901234567890123", "role": "doctor"}
	if got := call(base); got != http.StatusUnauthorized {
		t.Fatalf("token without exp: want 401, got %d", got)
	}
	withExp := jwt.MapClaims{"wallet": base["wallet"], "role": base["role"], "exp": time.Now().Add(time.Hour).Unix()}
	if got := call(withExp); got != http.StatusOK {
		t.Fatalf("control token with exp: want 200, got %d", got)
	}
}
