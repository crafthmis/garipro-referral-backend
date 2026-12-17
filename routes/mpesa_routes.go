package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
)

// RegisterMpesaRoutes registers the payment routes under rg (for example the /api group).
//
// authMW authenticates a user (it must set user_id and role in the Gin context); adminMW additionally gates the
// admin-only routes (list all, stuck, resolve). Both are passed in so this package does not import the
// middleware.
func RegisterMpesaRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc, adminMW gin.HandlerFunc) {
	pay := rg.Group("/payments/mpesa")
	pay.Use(authMW)
	{
		pay.POST("/initiate", controllers.InitiatePayment)
		pay.GET("/mine", controllers.ListMyPayments)
		pay.GET("/status/:checkoutRequestId", controllers.GetPaymentStatus)

		admin := pay.Group("")
		admin.Use(adminMW)
		{
			admin.GET("/", controllers.ListPayments)
			admin.GET("/stuck", controllers.ListStuckPayments)
			admin.POST("/:paymentId/resolve", controllers.ResolvePayment)
		}
	}
}
