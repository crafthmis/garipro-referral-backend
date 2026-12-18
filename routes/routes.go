package routes

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/utils"
)

// SetupRouter registers every route in one place, as in the LMS backend.
func SetupRouter(router *gin.Engine) *gin.Engine {
	// Public routes
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "ok"})
	})

	api := router.Group("/api")

	// OTP auth routes are public; GET /auth/permissions needs a signed-in user.
	RegisterAuthRoutes(api, utils.JWTWithRBACMiddleware())

	// Protected routes
	RegisterMpesaRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterQuestionRoutes(api, utils.JWTMiddleware())
	RegisterSchoolRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterInstructorRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterReferralRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterPurchaseRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterCommissionRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterInviteRoutes(api, utils.JWTWithRBACMiddleware())
	RegisterLOVRoutes(api, utils.JWTWithRBACMiddleware())

	return router
}
