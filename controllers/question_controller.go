package controllers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// respondQuestionError answers a QuestionError with its own status, code and data, anything else with 500.
func respondQuestionError(ctx *gin.Context, err error, failure string) {
	var qe *services.QuestionError
	if errors.As(err, &qe) {
		ctx.JSON(qe.Status, models.APIResponse{Success: false, Error: qe.Code, Message: qe.Message, Data: qe.Data})
		return
	}
	ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: failure, Message: err.Error()})
}

// questionCaller returns the signed-in user id; it answers 401 itself and returns false when there is none.
func questionCaller(ctx *gin.Context) (uint, bool) {
	id := ctx.GetUint("user_id")
	if id == 0 {
		ctx.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "unauthorized", Message: "Sign in first"})
		return 0, false
	}
	return id, true
}

// questionIsStaff is true for the roles that manage the question bank (content creator, admin).
func questionIsStaff(ctx *gin.Context) bool {
	role := ctx.GetString("role")
	return role == models.RoleContentCreator || role == models.RoleAdmin
}

// questionPathID reads a positive id from the path; it answers 400 itself and returns false when it is bad.
func questionPathID(ctx *gin.Context, name string) (uint, bool) {
	n, err := strconv.ParseUint(ctx.Param(name), 10, 32)
	if err != nil || n == 0 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "invalid_id", Message: "Invalid " + name})
		return 0, false
	}
	return uint(n), true
}

// RequireQuestionStaff lets only content creators and admins through (the question bank and test builder).
func RequireQuestionStaff() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !questionIsStaff(ctx) {
			ctx.AbortWithStatusJSON(http.StatusForbidden, models.APIResponse{Success: false, Error: "forbidden", Message: "Insufficient role"})
			return
		}
		ctx.Next()
	}
}

func GetQuestions(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.QuestionListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	result, err := services.GetQuestionsPaginated(ctx, userID, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to list questions")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result})
}

func GetQuestion(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	q, err := services.GetQuestionByID(ctx, id)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to get question")
		return
	}
	if q == nil {
		ctx.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "not_found", Message: "Question not found"})
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: q})
}

func CreateQuestion(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.CreateQuestionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	req.AuthorID = userID
	req.AuthorRole = ctx.GetString("role")
	q, err := services.CreateQuestion(ctx, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to create question")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: q, Message: "Question created as a draft"})
}

func UpdateQuestion(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.UpdateQuestionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	req.QuestionID = id
	req.UserID = userID
	req.IsStaff = questionIsStaff(ctx)
	q, err := services.UpdateQuestion(ctx, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to update question")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: q, Message: "Question updated"})
}

func DeleteQuestion(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	if err := services.DeleteQuestion(ctx, id, userID, ctx.GetString("role") == models.RoleAdmin); err != nil {
		respondQuestionError(ctx, err, "Failed to delete question")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Question deleted"})
}

func GetQuestionUsage(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	usage, err := services.GetQuestionUsage(ctx, id)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to get question usage")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: usage})
}

// archiveHandler builds the archive and restore handlers, which differ only in the flag.
func archiveHandler(archive bool, message string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		userID, ok := questionCaller(ctx)
		if !ok {
			return
		}
		id, ok := questionPathID(ctx, "id")
		if !ok {
			return
		}
		q, err := services.ArchiveQuestion(ctx, id, userID, questionIsStaff(ctx), archive)
		if err != nil {
			respondQuestionError(ctx, err, "Failed to change the archive state")
			return
		}
		ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: q, Message: message})
	}
}

var (
	ArchiveQuestion = archiveHandler(true, "Question archived")
	RestoreQuestion = archiveHandler(false, "Question restored")
)

func statusHandler(publish bool, message string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		userID, ok := questionCaller(ctx)
		if !ok {
			return
		}
		id, ok := questionPathID(ctx, "id")
		if !ok {
			return
		}
		q, err := services.SetQuestionStatus(ctx, id, userID, publish)
		if err != nil {
			respondQuestionError(ctx, err, "Failed to change the question status")
			return
		}
		ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: q, Message: message})
	}
}

var (
	PublishQuestion   = statusHandler(true, "Question published")
	UnpublishQuestion = statusHandler(false, "Question unpublished")
)
