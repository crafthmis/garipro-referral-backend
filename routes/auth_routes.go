package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
)

// RegisterAuthRoutes registers the public auth routes on rg (no JWT middleware).
func RegisterAuthRoutes(rg *gin.RouterGroup) {
	a := rg.Group("/auth")
	{
		a.POST("/otp/send", controllers.SendOTP)
		a.POST("/otp/verify", controllers.VerifyOTP)
	}
}
