package middlewares

import "github.com/gin-gonic/gin"

// AuthSignatureMiddleware is deprecated because static-message signing is vulnerable to replay attacks.
// It delegates directly to JWTAuthMiddleware (nonce login + HS256 JWT with expiration).
func AuthSignatureMiddleware() gin.HandlerFunc {
	return JWTAuthMiddleware()
}
