package routes

import (
	"github.com/gin-gonic/gin"

	"be/controllers"
	"be/middlewares"
)

// Limits for the unauthenticated auth endpoints, per client IP. A normal login is two requests
// (nonce + login) and registration one, so 10 at once and 20 per minute leaves room for retries.
const (
	authRatePerMinute = 20
	authBurst         = 10
	authMaxTrackedIPs = 10000
)

func RegisterRoutes(r *gin.Engine) {
	jsonLimit := middlewares.MaxBodyBytes(middlewares.MaxJSONBodyBytes)
	authLimit := middlewares.NewIPRateLimiter(authRatePerMinute, authBurst, authMaxTrackedIPs).Middleware()

	// Public routes
	r.GET("/api/services", controllers.GetServices)
	r.POST("/api/register", authLimit, jsonLimit, controllers.Register)
	r.POST("/api/nonce", authLimit, jsonLimit, controllers.RequestNonce)
	r.POST("/api/login", authLimit, jsonLimit, controllers.Login)

	api := r.Group("/api")
	api.Use(middlewares.JWTAuthMiddleware())
	api.Use(jsonLimit)
	{
		api.POST("/medical-record", middlewares.RequireRole("doctor"), controllers.CreateMedicalRecord)
		api.GET("/medical-record", controllers.GetMedicalRecords)
	}
}
