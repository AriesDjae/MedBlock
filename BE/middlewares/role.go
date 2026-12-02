package middlewares

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// RequireRole enforces role-based access control using the verified user_role
// set by JWTAuthMiddleware.
func RequireRole(allowedRoles ...string) gin.HandlerFunc {
	normalized := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		normalized[strings.ToLower(strings.TrimSpace(r))] = struct{}{}
	}

	return func(c *gin.Context) {
		roleVal, exists := c.Get("user_role")
		if !exists {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Role information required",
			})
			return
		}

		role, ok := roleVal.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Invalid role claim",
			})
			return
		}

		if _, allowed := normalized[strings.ToLower(strings.TrimSpace(role))]; !allowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Insufficient permissions for this resource",
			})
			return
		}

		c.Next()
	}
}
