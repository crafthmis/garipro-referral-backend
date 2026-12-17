package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// RegisterMpesaRoutes registers the payment routes under rg (for example the /api group).
//
// authMW authenticates a user (routes.go passes utils.JWTWithRBACMiddleware(), which reads the enabled
// flag and role from the database and sets user_id and role). The admin routes add RequirePermission:
// the list uses payments.read_all, the stuck list payments.read_stuck, the resolve payments.resolve (admin only).
func RegisterMpesaRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	pay := rg.Group("/payments/mpesa")
	pay.Use(authMW)
	{
		pay.POST("/initiate", controllers.InitiatePayment)
		pay.GET("/mine", controllers.ListMyPayments)
		pay.GET("/status/:checkoutRequestId", controllers.GetPaymentStatus)

		pay.GET("/", utils.RequirePermission("payments", "read_all"), controllers.ListPayments)
		pay.GET("/stuck", utils.RequirePermission("payments", "read_stuck"), controllers.ListStuckPayments)
		pay.POST("/:paymentId/resolve", utils.RequirePermission("payments", "resolve"), controllers.ResolvePayment)
	}
}
