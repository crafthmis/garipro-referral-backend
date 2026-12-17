package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// StartAttempt starts (or resumes) the signed-in student's attempt at a published test.
func StartAttempt(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	testID, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.StartAttemptRequest
	// The body is optional: an empty one means retake false.
	if ctx.Request.ContentLength != 0 {
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
			return
		}
	}
	result, err := services.StartAttempt(ctx, userID, testID, req.Retake)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to start the attempt")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result})
}

// GetAttempt returns the clock and progress of one of the caller's attempts.
func GetAttempt(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	clock, err := services.GetAttemptClock(ctx, userID, id)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to get the attempt")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: clock})
}

// SubmitAnswer grades and stores one answer of an open attempt.
func SubmitAnswer(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.SubmitAnswerRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	result, err := services.SubmitAnswer(ctx, userID, id, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to submit the answer")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: result})
}

// FinishAttempt closes and grades an attempt.
func FinishAttempt(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	result, err := services.FinishAttempt(ctx, userID, id)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to submit the attempt")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result, Message: "Attempt submitted"})
}

// GetAttemptResult returns the result and, once finished, the review with the right answers.
func GetAttemptResult(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	result, err := services.GetAttemptResult(ctx, userID, id)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to get the result")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result})
}

// GetMyAttempts lists the caller's attempts, optionally for one test (?tst_id=).
func GetMyAttempts(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	testID, _ := strconv.ParseUint(ctx.Query("tst_id"), 10, 32)
	page, _ := strconv.Atoi(ctx.Query("page"))
	pageSize, _ := strconv.Atoi(ctx.Query("page_size"))
	result, err := services.GetMyAttempts(ctx, userID, uint(testID), page, pageSize)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to list attempts")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result})
}
