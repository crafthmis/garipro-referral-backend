package routes

import (
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/config"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// Student sign-up allows this many requests per client address in this window (settings, read when the
// routes are registered; the defaults are 20 per 60 seconds).
const (
	envStudentRegisterRateMax           = "RATE_LIMIT_STUDENT_REGISTER_MAX"
	envStudentRegisterRateWindowSeconds = "RATE_LIMIT_STUDENT_REGISTER_WINDOW_SECONDS"
)

// RegisterPurchaseRoutes registers the student purchases and the student sign-up. The sign-up is public and
// rate limited like the referral link check; the purchases are behind permissions.
func RegisterPurchaseRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.POST("/students/register", utils.RateLimit("student register", config.EnvInt(envStudentRegisterRateMax, 20), time.Duration(config.EnvInt(envStudentRegisterRateWindowSeconds, 60))*time.Second), controllers.RegisterStudent)
	rg.POST("/purchases", authMW, utils.RequirePermission("purchases", "create"), controllers.StartPurchase)
	rg.GET("/purchases/mine", authMW, utils.RequirePermission("purchases", "read_own"), controllers.ListMyPurchases)
	rg.GET("/purchases", authMW, utils.RequirePermission("purchases", "read_all"), controllers.ListPurchases)
	rg.POST("/purchases/:id/refund", authMW, utils.RequirePermission("purchases", "refund"), controllers.RefundPurchase)
}
