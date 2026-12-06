package middlewares

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// IPRateLimiter is a per-client-IP token bucket for the unauthenticated auth endpoints
// (/api/nonce, /api/register, /api/login), which otherwise let anyone fill the nonce store,
// create accounts and burn signature checks as fast as they can send requests.
//
// The client IP comes from gin's ClientIP, so it is only as trustworthy as the engine's trusted
// proxy list: with none trusted (the default in NewRouter), X-Forwarded-For is ignored and a
// client cannot dodge the limit by rotating that header.
type IPRateLimiter struct {
	limit    rate.Limit
	burst    int
	maxIPs   int
	idleTTL  time.Duration
	now      func() time.Time
	mu       sync.Mutex
	visitors map[string]*visitor
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// NewIPRateLimiter allows each IP `burst` requests at once, refilled at perMinute per minute.
// At most maxIPs addresses are tracked; idle ones are dropped after 10 minutes.
func NewIPRateLimiter(perMinute float64, burst, maxIPs int) *IPRateLimiter {
	return &IPRateLimiter{
		limit:    rate.Limit(perMinute / 60),
		burst:    burst,
		maxIPs:   maxIPs,
		idleTTL:  10 * time.Minute,
		now:      time.Now,
		visitors: make(map[string]*visitor),
	}
}

// Allow reports whether a request from ip may proceed now.
func (l *IPRateLimiter) Allow(ip string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	v, ok := l.visitors[ip]
	if !ok {
		if len(l.visitors) >= l.maxIPs {
			l.pruneLocked(now)
		}
		if len(l.visitors) >= l.maxIPs {
			// still full of active clients: refuse rather than grow without bound
			return false
		}
		v = &visitor{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.visitors[ip] = v
	}
	v.lastSeen = now
	return v.limiter.AllowN(now, 1)
}

func (l *IPRateLimiter) pruneLocked(now time.Time) {
	for ip, v := range l.visitors {
		if now.Sub(v.lastSeen) > l.idleTTL {
			delete(l.visitors, ip)
		}
	}
}

// Middleware answers 429 with Retry-After once the caller's IP is over its limit.
func (l *IPRateLimiter) Middleware() gin.HandlerFunc {
	retryAfter := "60"
	if l.limit > 0 {
		retryAfter = strconv.Itoa(int(math.Ceil(1 / float64(l.limit))))
	}
	return func(c *gin.Context) {
		if !l.Allow(c.ClientIP()) {
			c.Header("Retry-After", retryAfter)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "too many requests; slow down",
			})
			return
		}
		c.Next()
	}
}
