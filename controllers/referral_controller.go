package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// CreateReferral POST /api/referrals (referrals.create): refer a future instructor. The link is sent
// to the referred person and never returned.
func CreateReferral(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.CreateReferralRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.CreateReferral(ctx, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to create the referral")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: out, Message: "Referral created"})
}

// VerifyReferral POST /api/referrals/verify (public): check a link and answer the apply token.
func VerifyReferral(ctx *gin.Context) {
	var req models.VerifyReferralRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.VerifyReferral(ctx, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to check the link")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// ListMyReferrals GET /api/instructors/me/referrals (referrals.read_own): the signed-in user's own referrals.
func ListMyReferrals(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.ReferralListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	list, err := services.ListReferrals(ctx, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to list referrals")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

// ListReferrals GET /api/staff/referrals (referrals.read_all): every referral.
func ListReferrals(ctx *gin.Context) {
	var req models.ReferralListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	list, err := services.ListReferrals(ctx, 0, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to list referrals")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

// RevokeReferral POST /api/staff/referrals/:id/revoke (referrals.revoke).
func RevokeReferral(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	out, err := services.RevokeReferral(ctx, id, userID)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to revoke the referral")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Referral revoked"})
}
