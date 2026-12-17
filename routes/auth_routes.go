package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
)

// RegisterAuthRoutes registers the auth routes on rg: the OTP routes are public (no JWT middleware),
// GET /auth/permissions needs a signed-in user (permissionsMW authenticates and reads the role from
// the database; routes.go passes utils.JWTWithRBACMiddleware()).
func RegisterAuthRoutes(rg *gin.RouterGroup, permissionsMW gin.HandlerFunc) {
	a := rg.Group("/auth")
	{
		a.POST("/otp/send", controllers.SendOTP)
		a.POST("/otp/verify", controllers.VerifyOTP)
		a.GET("/permissions", permissionsMW, controllers.GetMyPermissions)
	}
}
