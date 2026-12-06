package middlewares

import "github.com/gin-gonic/gin"

// SecurityHeaders sets response headers suited to a JSON/binary API that returns tokens and
// medical data:
//   - Cache-Control: no-store keeps JWTs and records out of browser and proxy caches;
//   - X-Content-Type-Options: nosniff stops a browser from rendering bytes served by
//     GET /api/ipfs/:hash (application/octet-stream) as HTML or script;
//   - a deny-all CSP, X-Frame-Options and Referrer-Policy, since no response is meant to be
//     rendered, framed or to leak its URL.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		c.Next()
	}
}
