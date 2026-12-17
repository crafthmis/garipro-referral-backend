package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// GetLOV GET /api/lov/:type (public): the enabled values of a list, as a bare array.
func GetLOV(ctx *gin.Context) {
	list, err := services.GetLOVs(ctx, ctx.Param("type"), false)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to read the list")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

// AdminListLOV GET /api/admin/lov/:type (lov.manage): every value of a list, disabled ones too.
func AdminListLOV(ctx *gin.Context) {
	list, err := services.GetLOVs(ctx, ctx.Param("type"), true)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to read the list")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

// AdminCreateLOV POST /api/admin/lov/:type (lov.manage).
func AdminCreateLOV(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.CreateLOVRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	v, err := services.CreateLOV(ctx, ctx.Param("type"), userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to add the value")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: v, Message: "Value added"})
}

// AdminUpdateLOV PUT /api/admin/lov/:type/:lovId (lov.manage).
func AdminUpdateLOV(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	lovID, ok := questionPathID(ctx, "lovId")
	if !ok {
		return
	}
	var req models.UpdateLOVRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	v, err := services.UpdateLOV(ctx, ctx.Param("type"), lovID, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to change the value")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: v, Message: "Value updated"})
}
