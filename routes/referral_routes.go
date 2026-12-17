package routes

import (
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/config"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// The link check allows this many requests per client address in this window (settings, read when the
// routes are registered; the defaults are 20 per 60 seconds).
const (
	envVerifyRateMax           = "RATE_LIMIT_REFERRAL_VERIFY_MAX"
	envVerifyRateWindowSeconds = "RATE_LIMIT_REFERRAL_VERIFY_WINDOW_SECONDS"
)

// RegisterReferralRoutes registers the instructor referrals (docs/instructor_api.md). The link check is
// public (the link is the credential; five wrong tries lock it, and one client address may make 20 checks
// a minute, then it gets 429 rate_limited); everything else is behind a permission.
func RegisterReferralRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.POST("/referrals/verify", utils.RateLimit("referral verify", config.EnvInt(envVerifyRateMax, 20), time.Duration(config.EnvInt(envVerifyRateWindowSeconds, 60))*time.Second), controllers.VerifyReferral)
	rg.POST("/referrals", authMW, utils.RequirePermission("referrals", "create"), controllers.CreateReferral)
	rg.GET("/instructors/me/referrals", authMW, utils.RequirePermission("referrals", "read_own"), controllers.ListMyReferrals)

	staff := rg.Group("/staff", authMW)
	{
		staff.GET("/referrals", utils.RequirePermission("referrals", "read_all"), controllers.ListReferrals)
		staff.POST("/referrals/:id/revoke", utils.RequirePermission("referrals", "revoke"), controllers.RevokeReferral)
	}
}
