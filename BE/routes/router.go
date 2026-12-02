package routes

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"be/middlewares"
	"be/utils"
)

// defaultCORSOrigins are the local frontend dev servers, used when CORS_ALLOWED_ORIGINS is unset.
var defaultCORSOrigins = []string{"http://localhost:5173", "http://localhost:3000"}

// NewRouter builds the production engine: recovery and access logging, trusted proxies,
// CORS, security headers, request logging and every API route.
func NewRouter() (*gin.Engine, error) {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	// gin trusts X-Forwarded-For from every peer by default, which lets any client choose the IP
	// that rate limiting and logs see. Trust only the proxies listed in TRUSTED_PROXIES (none if
	// unset, so ClientIP is the TCP peer address).
	if err := r.SetTrustedProxies(splitList(utils.GetEnv("TRUSTED_PROXIES", ""))); err != nil {
		return nil, err
	}

	origins := splitList(utils.GetEnv("CORS_ALLOWED_ORIGINS", ""))
	if len(origins) == 0 {
		origins = defaultCORSOrigins
	}
	r.Use(cors.New(cors.Config{
		AllowOrigins:     origins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Message", "X-Signature"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		AllowAllOrigins:  false,
	}))

	r.Use(middlewares.SecurityHeaders())
	r.Use(middlewares.RequestLogger())

	RegisterRoutes(r)
	RegisterIPFSRoutes(r)
	return r, nil
}

// NewServer wraps h in an http.Server with timeouts. gin's r.Run uses a server with none, so a
// client that sends headers or a body one byte at a time holds a connection open indefinitely
// (slowloris). The read and write timeouts leave room for a 10 MB upload on a slow link.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

// splitList parses a comma-separated env value, dropping blanks.
func splitList(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
