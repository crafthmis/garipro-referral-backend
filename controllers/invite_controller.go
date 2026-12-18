package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// RespondInviteError answers the errors of the invite domain (typed InstructorErrors, the same as the
// commission errors) with their own status and code; anything else is 500.
func RespondInviteError(ctx *gin.Context, err error, failure string) {
	respondInstructorError(ctx, err, failure)
}

func inviteListQuery(ctx *gin.Context) (models.InviteListRequest, bool) {
	var req models.InviteListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return req, false
	}
	if req.Limit < 0 || req.Offset < 0 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: "limit and offset must not be negative"})
		return req, false
	}
	return req, true
}

// CreateInvite POST /api/invites (invites.create): invite one student for one category. The link goes to the
// student by SMS and is returned here once.
//   - 201  data { invite_id, link, expires_at }
//   - 403  not_eligible; 409 already_owned / invite_exists; 429 daily_limit
//   - 422  validation_failed (data.fields), category_invalid, self_invite
func CreateInvite(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.CreateInviteRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.CreateInvite(ctx, userID, req)
	if err != nil {
		RespondInviteError(ctx, err, "Failed to create the invite")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: out, Message: "Invite created"})
}

// ListMyInvites GET /api/invites/mine (invites.read_own). Query: status, limit, offset.
func ListMyInvites(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	req, ok := inviteListQuery(ctx)
	if !ok {
		return
	}
	out, err := services.GetMyInvites(ctx, userID, req)
	if err != nil {
		RespondInviteError(ctx, err, "Failed to list your invites")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// ListInvites GET /api/invites (invites.read_all). Query: status, instructor_id, limit, offset.
func ListInvites(ctx *gin.Context) {
	req, ok := inviteListQuery(ctx)
	if !ok {
		return
	}
	out, err := services.GetInvites(ctx, req)
	if err != nil {
		RespondInviteError(ctx, err, "Failed to list invites")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// CancelInvite POST /api/invites/:id/cancel (invites.create): cancel the caller's own active invite.
//   - 200  data { invite_id, status }
//   - 404  invite_not_found; 409 invite_not_active
func CancelInvite(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	inviteID, ok := pathInt64(ctx, "id")
	if !ok {
		return
	}
	out, err := services.CancelInvite(ctx, inviteID, userID)
	if err != nil {
		RespondInviteError(ctx, err, "Failed to cancel the invite")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Invite cancelled"})
}

// VerifyInvite POST /api/invites/verify (public, rate limited): check a code. Every failure is 404 invite_invalid.
func VerifyInvite(ctx *gin.Context) {
	var req models.VerifyInviteRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.VerifyInvite(ctx, req)
	if err != nil {
		RespondInviteError(ctx, err, "Failed to check the invite")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}
