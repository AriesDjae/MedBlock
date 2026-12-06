package middlewares

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxJSONBodyBytes caps request bodies on the JSON endpoints. The largest legitimate body is a
// medical record (two addresses plus diagnosis and treatment text); 64 KB leaves ample room.
// The IPFS upload route sets its own, larger limit.
const MaxJSONBodyBytes int64 = 64 << 10

// MaxBodyBytes rejects requests whose declared Content-Length exceeds limit with 413 and caps the
// body reader for requests that do not declare one (chunked), so a client cannot make the server
// buffer an unbounded body while decoding JSON.
func MaxBodyBytes(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": "request body too large",
			})
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}
