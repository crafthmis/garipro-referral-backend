package routes

import (
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// Student sign-up allows this many requests per client address in this window.
const (
	studentRegisterRateMax    = 20
	studentRegisterRateWindow = time.Minute
)

// RegisterPurchaseRoutes registers the student purchases and the student sign-up. The sign-up is public and
// rate limited like the referral link check; the purchases are behind permissions.
func RegisterPurchaseRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.POST("/students/register", utils.RateLimit("student register", studentRegisterRateMax, studentRegisterRateWindow), controllers.RegisterStudent)
	rg.POST("/purchases", authMW, utils.RequirePermission("purchases", "create"), controllers.StartPurchase)
	rg.GET("/purchases/mine", authMW, utils.RequirePermission("purchases", "read_own"), controllers.ListMyPurchases)
	rg.GET("/purchases", authMW, utils.RequirePermission("purchases", "read_all"), controllers.ListPurchases)
}
