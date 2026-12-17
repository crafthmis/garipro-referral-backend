package routes

import (
	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
)

// RegisterQuestionRoutes registers the question bank, tests and attempts under rg. auth is the JWT
// middleware (it sets "user_id" and "role"). Question and test management is for content creators and
// admins; reading published tests and taking attempts is for any signed-in user.
// Instructor question writing (stage R8) is not routed yet.
func RegisterQuestionRoutes(rg *gin.RouterGroup, auth gin.HandlerFunc) {
	staff := controllers.RequireQuestionStaff()

	questions := rg.Group("/questions", auth, staff)
	{
		questions.GET("", controllers.GetQuestions)
		questions.POST("", controllers.CreateQuestion)
		questions.GET("/:id", controllers.GetQuestion)
		questions.PUT("/:id", controllers.UpdateQuestion)
		questions.DELETE("/:id", controllers.DeleteQuestion)
		questions.GET("/:id/usage", controllers.GetQuestionUsage)
		questions.POST("/:id/archive", controllers.ArchiveQuestion)
		questions.POST("/:id/restore", controllers.RestoreQuestion)
		questions.POST("/:id/publish", controllers.PublishQuestion)
		questions.POST("/:id/unpublish", controllers.UnpublishQuestion)
	}

	tests := rg.Group("/tests", auth)
	{
		tests.GET("", controllers.GetTests)
		tests.GET("/:id", controllers.GetTest)
		tests.POST("/:id/attempts", controllers.StartAttempt)

		tests.POST("", staff, controllers.CreateTest)
		tests.PUT("/:id", staff, controllers.UpdateTest)
		tests.POST("/:id/publish", staff, controllers.PublishTest)
		tests.POST("/:id/unpublish", staff, controllers.UnpublishTest)
		tests.POST("/:id/questions", staff, controllers.AddQuestionToTest)
		tests.DELETE("/:id/questions/:qid", staff, controllers.RemoveQuestionFromTest)
	}

	attempts := rg.Group("/attempts", auth)
	{
		attempts.GET("/my", controllers.GetMyAttempts)
		attempts.GET("/:id", controllers.GetAttempt)
		attempts.POST("/:id/answers", controllers.SubmitAnswer)
		attempts.POST("/:id/submit", controllers.FinishAttempt)
		attempts.GET("/:id/result", controllers.GetAttemptResult)
	}
}
