package routes

import (
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/config"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// The public code check allows this many requests per client address in this window (settings, read when the
// routes are registered; the defaults are 20 per 60 seconds).
const (
	envInviteVerifyRateMax           = "RATE_LIMIT_INVITE_VERIFY_MAX"
	envInviteVerifyRateWindowSeconds = "RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS"
)

// RegisterInviteRoutes registers the student invites (R3, docs/invite_api.md). The code check is public and
// rate limited; everything else needs a signed-in user and a permission. /invites/mine and /invites/verify are
// fixed paths beside the "/invites/:id/cancel" route (different method or depth, so they never clash).
func RegisterInviteRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.POST("/invites/verify", utils.RateLimit("invite verify", config.EnvInt(envInviteVerifyRateMax, 20), time.Duration(config.EnvInt(envInviteVerifyRateWindowSeconds, 60))*time.Second), controllers.VerifyInvite)
	rg.POST("/invites", authMW, utils.RequirePermission("invites", "create"), controllers.CreateInvite)
	rg.GET("/invites/mine", authMW, utils.RequirePermission("invites", "read_own"), controllers.ListMyInvites)
	rg.POST("/invites/:id/cancel", authMW, utils.RequirePermission("invites", "create"), controllers.CancelInvite)
	rg.GET("/invites", authMW, utils.RequirePermission("invites", "read_all"), controllers.ListInvites)
}
