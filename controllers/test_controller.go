package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// GetTests lists tests: staff see every status, everyone else only published tests.
func GetTests(ctx *gin.Context) {
	if _, ok := questionCaller(ctx); !ok {
		return
	}
	var req models.TestListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	result, err := services.GetTests(ctx, req, !questionIsStaff(ctx))
	if err != nil {
		respondQuestionError(ctx, err, "Failed to list tests")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result})
}

// GetTest returns a test with its questions: the full version for staff, the student version (no correct
// answers, published only) for everyone else.
func GetTest(ctx *gin.Context) {
	if _, ok := questionCaller(ctx); !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	test, err := services.GetTest(ctx, id, questionIsStaff(ctx))
	if err != nil {
		respondQuestionError(ctx, err, "Failed to get test")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: test})
}

func CreateTest(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.CreateTestRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	req.CreatedBy = userID
	test, err := services.CreateTest(ctx, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to create test")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: test, Message: "Test created as a draft"})
}

func UpdateTest(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.UpdateTestRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	req.TestID = id
	test, err := services.UpdateTest(ctx, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to update test")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: test, Message: "Test updated"})
}

func testStatusHandler(publish bool, message string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		id, ok := questionPathID(ctx, "id")
		if !ok {
			return
		}
		test, err := services.SetTestStatus(ctx, id, publish)
		if err != nil {
			respondQuestionError(ctx, err, "Failed to change the test status")
			return
		}
		ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: test, Message: message})
	}
}

var (
	PublishTest   = testStatusHandler(true, "Test published")
	UnpublishTest = testStatusHandler(false, "Test unpublished")
)

func AddQuestionToTest(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.AddTestQuestionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	test, err := services.AddQuestionToTest(ctx, id, req)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to add the question to the test")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: test, Message: "Question added to the test"})
}

func RemoveQuestionFromTest(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	qid, ok := questionPathID(ctx, "qid")
	if !ok {
		return
	}
	test, err := services.RemoveQuestionFromTest(ctx, id, qid)
	if err != nil {
		respondQuestionError(ctx, err, "Failed to remove the question from the test")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: test, Message: "Question removed from the test"})
}
