package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// RegisterSchoolRoutes registers the school registry under rg (stage R1). authMW is the JWT
// middleware (routes.go passes utils.JWTWithRBACMiddleware(), which sets "user_id" and the database
// "role").
//
// The three public reads need no token because the sign-up picker uses them before an account exists.
// NOTE: rate limiting is not built yet; add it to these before they face the internet.
//
// The branch routes (POST /schools/:id/branches, GET /admin/school-branches, POST
// /admin/school-branches/:id/verify) are not registered; their controllers, services and SQL stay.
func RegisterSchoolRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	schools := rg.Group("/schools")
	{
		schools.GET("/search", controllers.SearchSchools)
		schools.GET("/:id", controllers.GetSchool)
		schools.GET("/:id/branches", controllers.GetSchoolBranches)
	}

	// Staff (content creator or admin) add a school that is missing.
	rg.POST("/schools", authMW, utils.RequirePermission("schools", "create"), controllers.ProposeSchool)

	admin := rg.Group("/admin", authMW)
	{
		admin.GET("/schools", utils.RequirePermission("schools", "verify"), controllers.ListSchoolsForReview)
		admin.POST("/schools/:id/verify", utils.RequirePermission("schools", "verify"), controllers.VerifySchool)
		admin.PUT("/schools/:id", utils.RequirePermission("schools", "edit"), controllers.EditSchool)
		admin.POST("/schools/:id/merge", utils.RequirePermission("schools", "merge"), controllers.MergeSchool)
	}
}
