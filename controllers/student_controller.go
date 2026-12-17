package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// RegisterStudent POST /api/students/register (public, rate limited): create a student account. Nobody is
// signed in and no token is returned; the student signs in with the one-time code. 409 account_exists for a
// duplicate email or phone, 422 validation_failed for a bad field, 400 for an invalid body.
func RegisterStudent(ctx *gin.Context) {
	var req models.RegisterStudentRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	if _, err := services.RegisterStudent(ctx, req); err != nil {
		respondInstructorError(ctx, err, "Failed to register")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Message: "Account created. Sign in with the code we send you."})
}
