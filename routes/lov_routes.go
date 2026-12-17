package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// RegisterLOVRoutes registers the lists of values (docs/instructor_api.md): the public read of the
// enabled values and the admin editor behind lov.manage.
func RegisterLOVRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.GET("/lov/:type", controllers.GetLOV)

	admin := rg.Group("/admin/lov", authMW)
	{
		admin.GET("/:type", utils.RequirePermission("lov", "manage"), controllers.AdminListLOV)
		admin.POST("/:type", utils.RequirePermission("lov", "manage"), controllers.AdminCreateLOV)
		admin.PUT("/:type/:lovId", utils.RequirePermission("lov", "manage"), controllers.AdminUpdateLOV)
	}
}
