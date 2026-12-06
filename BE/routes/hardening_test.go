package routes

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"be/services"
)

func newProdRouter(t *testing.T) *gin.Engine {
	t.Helper()
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("ENCRYPTION_KEY", "")
	usePinner(t, func([]byte, string) (string, error) { return fakeCID, nil })
	r, err := NewRouter()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func nonceRequest(remoteAddr, forwardedFor string) *http.Request {
	body := fmt.Sprintf(`{"wallet":"0x%s"}`, strings.Repeat("ab", 20))
	req := httptest.NewRequest(http.MethodPost, "/api/nonce", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	return req
}

func serve(r http.Handler, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// Each public auth endpoint is rate limited per client IP, and a client cannot reset its bucket
// by sending a different X-Forwarded-For on each request.
func TestAuthEndpointsRateLimitedPerIP(t *testing.T) {
	r := newProdRouter(t)
	for i := 0; i < authBurst; i++ {
		if w := serve(r, nonceRequest("198.51.100.7:4000", fmt.Sprintf("10.9.9.%d", i))); w.Code != http.StatusOK {
			t.Fatalf("request %d within burst: want 200, got %d (%s)", i+1, w.Code, w.Body.String())
		}
	}
	if w := serve(r, nonceRequest("198.51.100.7:4000", "10.9.9.250")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("over burst with a spoofed X-Forwarded-For: want 429, got %d", w.Code)
	}
	if w := serve(r, nonceRequest("198.51.100.8:4000", "")); w.Code != http.StatusOK {
		t.Fatalf("another client IP must not be limited: got %d", w.Code)
	}

	for _, path := range []string{"/api/register", "/api/login"} {
		var last int
		for i := 0; i <= authBurst; i++ {
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.RemoteAddr = "198.51.100.9:4000"
			last = serve(r, req).Code
		}
		if last != http.StatusTooManyRequests {
			t.Errorf("%s: request over the burst got %d, want 429", path, last)
		}
	}
}

// Behind a reverse proxy listed in TRUSTED_PROXIES, the limit applies to the real client the
// proxy reports rather than to the proxy itself.
func TestTrustedProxiesFromEnv(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "10.0.0.1")
	r := newProdRouter(t)
	for i := 0; i < authBurst; i++ {
		_ = serve(r, nonceRequest("10.0.0.1:5000", "203.0.113.1"))
	}
	if w := serve(r, nonceRequest("10.0.0.1:5000", "203.0.113.1")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("client behind trusted proxy over burst: want 429, got %d", w.Code)
	}
	if w := serve(r, nonceRequest("10.0.0.1:5000", "203.0.113.2")); w.Code != http.StatusOK {
		t.Fatalf("a different client behind the same proxy must have its own bucket: got %d", w.Code)
	}
}

func TestJSONEndpointsRejectOversizedBodies(t *testing.T) {
	r := newRouter(t)
	big := `{"wallet":"` + strings.Repeat("a", 1<<20) + `"}`

	req := httptest.NewRequest(http.MethodPost, "/api/nonce", strings.NewReader(big))
	req.Header.Set("Content-Type", "application/json")
	if w := serve(r, req); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("POST /api/nonce with 1 MB body: want 413, got %d", w.Code)
	}

	// an authorized doctor still cannot post a record larger than the JSON limit
	services.ResetMedicalStoreForTest()
	t.Cleanup(services.ResetMedicalStoreForTest)
	patient, doctor := newWallet(t), newWallet(t)
	restore := services.SetPatientAccessChecker(grants{patient: {doctor: true}})
	defer restore()
	body := fmt.Sprintf(`{"patient_address":%q,"diagnosis":%q}`, patient, strings.Repeat("x", 100<<10))
	req = httptest.NewRequest(http.MethodPost, "/api/medical-record", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenFor(t, doctor, "doctor"))
	if w := serve(r, req); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("POST /api/medical-record with 100 KB body: want 413, got %d", w.Code)
	}

	// same with no Content-Length (chunked): decoding stops at the limit
	req = httptest.NewRequest(http.MethodPost, "/api/medical-record", io.NopCloser(bytes.NewReader([]byte(body))))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenFor(t, doctor, "doctor"))
	if w := serve(r, req); w.Code != http.StatusBadRequest {
		t.Errorf("chunked 100 KB record: want 400, got %d", w.Code)
	}
	if n := len(services.GetAllMedicalRecords()); n != 0 {
		t.Errorf("oversized requests stored %d records", n)
	}
}

func TestRouterSetsSecurityHeadersAndCORS(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.org, https://admin.example.org")
	r := newProdRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/api/medical-record", nil)
	req.Header.Set("Origin", "https://app.example.org")
	w := serve(r, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 without token, got %d", w.Code)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing from API response")
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.org" {
		t.Errorf("allowed origin not echoed: %q", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/medical-record", nil)
	req.Header.Set("Origin", "https://evil.example")
	if got := serve(r, req).Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("unlisted origin must not be allowed, got %q", got)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/medical-record", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	if got := serve(r, req).Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("dev origin must not be allowed once CORS_ALLOWED_ORIGINS is set, got %q", got)
	}
}

func TestNewServerHasTimeouts(t *testing.T) {
	s := NewServer(":0", http.NewServeMux())
	if s.ReadHeaderTimeout <= 0 || s.ReadTimeout <= 0 || s.WriteTimeout <= 0 || s.IdleTimeout <= 0 {
		t.Fatalf("server timeouts must be set: %+v", s)
	}
	if s.MaxHeaderBytes <= 0 || s.MaxHeaderBytes > 1<<20 {
		t.Fatalf("MaxHeaderBytes = %d", s.MaxHeaderBytes)
	}
}

// NewRouter must register the same route table the route tests check.
func TestNewRouterRegistersAllRoutes(t *testing.T) {
	got := map[string]bool{}
	for _, rt := range newProdRouter(t).Routes() {
		got[rt.Method+" "+rt.Path] = true
	}
	for _, rt := range newRouter(t).Routes() {
		if !got[rt.Method+" "+rt.Path] {
			t.Errorf("NewRouter is missing %s %s", rt.Method, rt.Path)
		}
	}
}
