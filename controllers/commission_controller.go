package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// RespondCommissionError answers the errors of the commission and payout domain (typed InstructorErrors,
// the same as the purchase errors) with their own status and code; anything else is 500.
func RespondCommissionError(ctx *gin.Context, err error, failure string) {
	respondInstructorError(ctx, err, failure)
}

// pathInt64 reads a positive id from the path; it answers 400 itself and returns false when it is bad.
func pathInt64(ctx *gin.Context, name string) (int64, bool) {
	n, err := strconv.ParseInt(ctx.Param(name), 10, 64)
	if err != nil || n <= 0 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "invalid_id", Message: "Invalid " + name})
		return 0, false
	}
	return n, true
}

// ListMyCommissions GET /api/commissions/mine (commissions.read_own): the signed-in earner's totals and rows.
func ListMyCommissions(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	out, err := services.GetMyCommissions(ctx, userID)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to list your commissions")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// ListCommissions GET /api/commissions (commissions.read_all). Query: status, user_id, limit, offset.
func ListCommissions(ctx *gin.Context) {
	var filters models.CommissionFilters
	if err := ctx.ShouldBindQuery(&filters); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	if filters.Limit < 0 || filters.Offset < 0 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: "limit and offset must not be negative"})
		return
	}
	out, err := services.GetCommissions(ctx, filters)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to list commissions")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// RefundPurchase POST /api/purchases/:id/refund (purchases.refund): refund a paid purchase.
//   - 200  data { reversed, clawbacks }
//   - 404  purchase_not_found
//   - 409  purchase_not_paid (also a second refund)
//   - 422  validation_failed (reason)
func RefundPurchase(ctx *gin.Context) {
	actorID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	purchaseID, ok := pathInt64(ctx, "id")
	if !ok {
		return
	}
	var req models.RefundPurchaseRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.RefundPurchase(ctx, purchaseID, actorID, req.Reason)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to refund the purchase")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Purchase refunded"})
}
