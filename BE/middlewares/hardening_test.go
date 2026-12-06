package middlewares

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestIPRateLimiter_BurstRefillAndIsolation(t *testing.T) {
	l := NewIPRateLimiter(60, 3, 100) // 1 per second, burst 3
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if !l.Allow("198.51.100.1") {
			t.Fatalf("request %d within burst was refused", i+1)
		}
	}
	if l.Allow("198.51.100.1") {
		t.Fatal("request over the burst must be refused")
	}
	if !l.Allow("198.51.100.2") {
		t.Fatal("another IP must have its own bucket")
	}
	now = now.Add(time.Second)
	if !l.Allow("198.51.100.1") {
		t.Fatal("one token must refill after one second")
	}
	if l.Allow("198.51.100.1") {
		t.Fatal("only one token refills per second")
	}
}

// The visitor map must not grow without bound when requests come from many addresses.
func TestIPRateLimiter_TracksAtMostMaxIPs(t *testing.T) {
	l := NewIPRateLimiter(60, 1, 5)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	for i := 0; i < 5; i++ {
		if !l.Allow(fmt.Sprintf("203.0.113.%d", i)) {
			t.Fatalf("IP %d under the cap was refused", i)
		}
	}
	if l.Allow("203.0.113.99") {
		t.Fatal("a new IP must be refused while the map is full of active clients")
	}
	if got := len(l.visitors); got != 5 {
		t.Fatalf("tracked %d IPs, want 5", got)
	}
	now = now.Add(l.idleTTL + time.Second)
	if !l.Allow("203.0.113.99") {
		t.Fatal("idle entries must be pruned so new IPs are accepted again")
	}
	if got := len(l.visitors); got != 1 {
		t.Fatalf("after pruning tracked %d IPs, want 1", got)
	}
}

func TestIPRateLimiter_MiddlewareAnswers429(t *testing.T) {
	r := gin.New()
	r.GET("/x", NewIPRateLimiter(60, 1, 10).Middleware(), func(c *gin.Context) { c.Status(http.StatusOK) })

	first := httptest.NewRecorder()
	r.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/x", nil))
	second := httptest.NewRecorder()
	r.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/x", nil))
	if first.Code != http.StatusOK || second.Code != http.StatusTooManyRequests {
		t.Fatalf("want 200 then 429, got %d then %d", first.Code, second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("429 must carry Retry-After")
	}
}

func TestMaxBodyBytes(t *testing.T) {
	var handlerRead int
	r := gin.New()
	r.POST("/x", MaxBodyBytes(16), func(c *gin.Context) {
		b, err := io.ReadAll(c.Request.Body)
		handlerRead = len(b)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusOK)
	})

	// declared too large: refused before the handler runs
	handlerRead = -1
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(strings.Repeat("a", 17))))
	if w.Code != http.StatusRequestEntityTooLarge || handlerRead != -1 {
		t.Fatalf("declared oversize: want 413 without running the handler, got %d (read %d)", w.Code, handlerRead)
	}

	// undeclared length (chunked): the reader stops at the limit
	req := httptest.NewRequest(http.MethodPost, "/x", io.NopCloser(strings.NewReader(strings.Repeat("a", 1<<20))))
	req.ContentLength = -1
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || handlerRead > 16 {
		t.Fatalf("chunked oversize: want 400 after reading at most 16 bytes, got %d (read %d)", w.Code, handlerRead)
	}

	// within the limit passes through untouched
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("small")))
	if w.Code != http.StatusOK || handlerRead != 5 {
		t.Fatalf("small body: want 200 reading 5 bytes, got %d (read %d)", w.Code, handlerRead)
	}
}

func TestSecurityHeaders(t *testing.T) {
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/x", func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	want := map[string]string{
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	}
	for k, v := range want {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("CSP must deny all content")
	}
}
