package middlewares

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"be/utils"
)

// JWTAuthMiddleware validates Authorization: Bearer <token> (HS256 with exp)
// and sets verified wallet_address and user_role in Gin context.
func JWTAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Authorization header required",
			})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid Authorization header format",
			})
			return
		}

		wallet, role, err := utils.ParseJWT(strings.TrimSpace(parts[1]))
		if err != nil {
			utils.Logger.WithFields(map[string]interface{}{
				"path":  c.Request.URL.Path,
				"error": err.Error(),
			}).Warn("auth: invalid or expired JWT")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or expired token",
			})
			return
		}

		c.Set("wallet_address", wallet)
		c.Set("user_role", role)
		c.Next()
	}
}
