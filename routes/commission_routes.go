package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// RegisterCommissionRoutes registers the commissions, payout details and payouts (R4). Every route needs a
// signed-in user and a permission; /payouts/pause, /payouts/schedule and /payouts/batches are fixed paths, registered beside the
// ":id" routes of a different prefix so they never clash.
func RegisterCommissionRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	// Earner
	rg.GET("/commissions/mine", authMW, utils.RequirePermission("commissions", "read_own"), controllers.ListMyCommissions)
	rg.GET("/payout-details/mine", authMW, utils.RequirePermission("payout_details", "manage_own"), controllers.GetMyPayoutDetails)
	rg.PUT("/payout-details/mine", authMW, utils.RequirePermission("payout_details", "manage_own"), controllers.SaveMyPayoutDetails)

	// Staff
	rg.GET("/commissions", authMW, utils.RequirePermission("commissions", "read_all"), controllers.ListCommissions)
	rg.GET("/payout-details", authMW, utils.RequirePermission("payouts", "read_all"), controllers.ListPayoutDetails)
	rg.POST("/payout-details/:userId/verify", authMW, utils.RequirePermission("payouts", "manage"), controllers.VerifyPayoutDetails)
	rg.GET("/payouts/batches", authMW, utils.RequirePermission("payouts", "read_all"), controllers.ListPayoutBatches)
	rg.GET("/payouts/batches/:id", authMW, utils.RequirePermission("payouts", "read_all"), controllers.GetPayoutBatch)
	rg.GET("/payouts/batches/:id/wht-schedule", authMW, utils.RequirePermission("payouts", "read_all"), controllers.GetPayoutWHTSchedule)
	rg.POST("/payouts/:id/mark-paid", authMW, utils.RequirePermission("payouts", "manage"), controllers.MarkPayoutPaid)
	rg.POST("/payouts/:id/mark-failed", authMW, utils.RequirePermission("payouts", "manage"), controllers.MarkPayoutFailed)
	rg.GET("/payouts/pause", authMW, utils.RequirePermission("payouts", "read_all"), controllers.GetPayoutsPaused)
	rg.PUT("/payouts/pause", authMW, utils.RequirePermission("payouts", "manage"), controllers.SetPayoutsPaused)
	rg.GET("/payouts/schedule", authMW, utils.RequirePermission("payouts", "read_all"), controllers.GetPayoutSchedule)
	rg.PUT("/payouts/schedule", authMW, utils.RequirePermission("payouts", "manage"), controllers.SetPayoutSchedule)
}
