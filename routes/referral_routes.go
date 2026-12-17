package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// RegisterReferralRoutes registers the instructor referrals (docs/instructor_api.md). The link check is
// public (the link is the credential; five wrong tries lock it); everything else is behind a
// permission.
func RegisterReferralRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.POST("/referrals/verify", controllers.VerifyReferral)
	rg.POST("/referrals", authMW, utils.RequirePermission("referrals", "create"), controllers.CreateReferral)
	rg.GET("/instructors/me/referrals", authMW, utils.RequirePermission("referrals", "read_own"), controllers.ListMyReferrals)

	staff := rg.Group("/staff", authMW)
	{
		staff.GET("/referrals", utils.RequirePermission("referrals", "read_all"), controllers.ListReferrals)
		staff.POST("/referrals/:id/revoke", utils.RequirePermission("referrals", "revoke"), controllers.RevokeReferral)
	}
}
