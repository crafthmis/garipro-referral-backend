package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/utils"
)

// RegisterInstructorRoutes registers the instructor onboarding API (docs/instructor_api.md) under rg.
// authMW is the JWT middleware (routes.go passes utils.JWTWithRBACMiddleware(), which reads the role
// and the enabled flag from the database on every request); every protected route is behind a
// permission. The sign-up is public: NOTE rate limiting is not built yet, add it before it faces
// the internet.
func RegisterInstructorRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	// Public sign-up (multipart/form-data).
	rg.POST("/instructor-applications", controllers.SubmitInstructorApplication)

	// Staff: content creators and admins.
	staff := rg.Group("/staff", authMW)
	{
		staff.GET("/applications", utils.RequirePermission("applications", "read"), controllers.ListApplications)
		staff.GET("/applications/:id", utils.RequirePermission("applications", "read"), controllers.GetApplication)
		staff.PUT("/applications/:id", utils.RequirePermission("applications", "edit"), controllers.EditApplication)
		staff.POST("/applications/:id/approve", utils.RequirePermission("applications", "approve"), controllers.ApproveApplication)
		staff.POST("/applications/:id/reject", utils.RequirePermission("applications", "reject"), controllers.RejectApplication)
		staff.GET("/applications/:id/files/:fileId/link", utils.RequirePermission("applications", "read_files"), controllers.GetApplicationFileLink)

		staff.POST("/instructors", utils.RequirePermission("instructors", "create"), controllers.CreateStaffInstructor)
		staff.GET("/instructors", utils.RequirePermission("instructors", "read"), controllers.ListInstructors)
		staff.GET("/instructors/:id", utils.RequirePermission("instructors", "read"), controllers.GetInstructor)
		staff.POST("/instructors/:id/suspend", utils.RequirePermission("instructors", "suspend"), controllers.SuspendInstructor)
		staff.POST("/instructors/:id/reinstate", utils.RequirePermission("instructors", "reinstate"), controllers.ReinstateInstructor)
		staff.PUT("/instructors/:id/placement", utils.RequirePermission("instructors", "change_placement"), controllers.ChangeInstructorPlacement)

		staff.POST("/users", utils.RequirePermission("staff_users", "create"), controllers.CreateStaffUser)
	}

	// The signed-in instructor.
	me := rg.Group("/instructors/me", authMW)
	{
		me.GET("", utils.RequirePermission("instructors", "read_own"), controllers.GetMyInstructor)
		me.GET("/applications/:id/files/:fileId/link", utils.RequirePermission("instructors", "read_own"), controllers.GetMyApplicationFileLink)
		me.PUT("/school", utils.RequirePermission("instructors", "change_own_school"), controllers.ChangeMySchool)
		me.PUT("/branch", utils.RequirePermission("instructors", "change_own_branch"), controllers.ChangeMyBranch)
	}
}
