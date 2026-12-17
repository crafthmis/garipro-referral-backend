package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// respondSchoolError answers a SchoolError with its own status, code and data, anything else with 500.
func respondSchoolError(ctx *gin.Context, err error, failure string) {
	var se *services.SchoolError
	if errors.As(err, &se) {
		ctx.JSON(se.Status, models.APIResponse{Success: false, Error: se.Code, Message: se.Message, Data: se.Data})
		return
	}
	ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: failure, Message: err.Error()})
}

func schoolNotFound(ctx *gin.Context, what string) {
	ctx.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: what + "_not_found", Message: "Not found", Data: map[string]any{"code": what + "_not_found"}})
}

func SearchSchools(ctx *gin.Context) {
	var req models.SchoolSearchRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	schools, err := services.SearchSchools(ctx, req)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to search schools")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: schools})
}

func GetSchool(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	school, err := services.GetSchool(ctx, id)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to get school")
		return
	}
	if school == nil {
		schoolNotFound(ctx, "school")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: school})
}

func GetSchoolBranches(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	school, err := services.GetSchool(ctx, id)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to list branches")
		return
	}
	if school == nil {
		schoolNotFound(ctx, "school")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: school.Branches})
}

func ProposeSchool(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.ProposeSchoolRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	result, err := services.ProposeSchool(ctx, userID, req)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to add school")
		return
	}
	status, msg := http.StatusCreated, "School added"
	if result.Existing {
		status, msg = http.StatusOK, "This school is already in the registry"
	}
	ctx.JSON(status, models.APIResponse{Success: true, Data: result, Message: msg})
}

func ProposeSchoolBranch(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.ProposeSchoolBranchRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	result, err := services.ProposeSchoolBranch(ctx, id, userID, req)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to add branch")
		return
	}
	status, msg := http.StatusCreated, "Branch added"
	if result.Existing {
		status, msg = http.StatusOK, "This branch is already in the registry"
	}
	ctx.JSON(status, models.APIResponse{Success: true, Data: result, Message: msg})
}

func ListSchoolsForReview(ctx *gin.Context) {
	var req models.SchoolReviewRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	list, err := services.ListSchoolsForReview(ctx, req)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to list schools")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

func ListBranchesForReview(ctx *gin.Context) {
	var req models.SchoolReviewRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	list, err := services.ListBranchesForReview(ctx, req)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to list branches")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

func VerifySchool(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	if err := services.VerifySchool(ctx, id, userID); err != nil {
		respondSchoolError(ctx, err, "Failed to verify school")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "School verified"})
}

func VerifySchoolBranch(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	if err := services.VerifySchoolBranch(ctx, id, userID); err != nil {
		respondSchoolError(ctx, err, "Failed to verify branch")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Branch verified"})
}

func MergeSchool(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.MergeSchoolRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	if err := services.MergeSchool(ctx, id, req.IntoSchoolID, userID); err != nil {
		respondSchoolError(ctx, err, "Failed to merge schools")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Schools merged"})
}

// EditSchool PUT /api/admin/schools/:id (schools.edit).
func EditSchool(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.EditSchoolRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	school, err := services.EditSchool(ctx, id, userID, req)
	if err != nil {
		respondSchoolError(ctx, err, "Failed to edit the school")
		return
	}
	if school == nil {
		schoolNotFound(ctx, "school")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: school, Message: "School updated"})
}
