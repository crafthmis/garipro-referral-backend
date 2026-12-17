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

	// Auth routes are public (no JWT middleware).
	RegisterAuthRoutes(api)

	// Protected routes
	RegisterMpesaRoutes(api, utils.JWTMiddleware(), utils.RequireRole("admin"))
	RegisterQuestionRoutes(api, utils.JWTMiddleware())

	return router
}
