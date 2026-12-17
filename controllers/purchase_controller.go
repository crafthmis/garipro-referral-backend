package controllers

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// StartPurchase POST /api/purchases (purchases.create): buy a licence category. The payment is synchronous
// (see InitiatePayment), so this call returns once the student has paid, cancelled or timed out.
//   - 201  paid (data.payment.status "completed") or paid and still being prepared ("processing")
//   - 402  not paid: payment_cancelled or payment_failed
//   - 409  already_purchased, or an earlier payment is still in progress (payment_in_progress)
//   - 422  category_invalid or a missing phone
//   - 502  no trustworthy result: gateway_unavailable, gateway_timeout or payment_unconfirmed
func StartPurchase(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.StartPurchaseRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.StartPurchase(ctx, userID, req)
	if err != nil {
		respondPurchaseError(ctx, err, userID)
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: out, Message: out.Payment.Message})
}

// respondPurchaseError maps the payment errors like InitiatePayment does; the other errors are the
// purchase and instructor domain errors, and anything else is 500.
func respondPurchaseError(ctx *gin.Context, err error, userID uint) {
	var inProgress *services.PaymentInProgressError
	if errors.As(err, &inProgress) {
		ctx.JSON(http.StatusConflict, models.APIResponse{
			Success: false,
			Error:   "payment_in_progress",
			Message: "An earlier payment is still awaiting confirmation from M-Pesa.",
		})
		return
	}
	var declined *services.PaymentDeclinedError
	if errors.As(err, &declined) {
		code := "payment_failed"
		if declined.Status == services.MpesaStatusCancelled {
			code = "payment_cancelled"
		}
		ctx.JSON(http.StatusPaymentRequired, models.APIResponse{Success: false, Error: code, Message: declined.Message})
		return
	}
	var unavailable *services.GatewayUnavailableError
	if errors.As(err, &unavailable) {
		ctx.JSON(http.StatusBadGateway, models.APIResponse{Success: false, Error: unavailable.Code, Message: unavailable.Message})
		return
	}
	var pe *services.PaymentError
	if errors.As(err, &pe) {
		ctx.JSON(pe.Status, models.APIResponse{Success: false, Error: pe.Code, Message: pe.Message})
		return
	}
	log.Printf("[PurchaseStart] user=%d failed: %v", userID, err)
	respondInstructorError(ctx, err, "Failed to start the purchase")
}

// ListMyPurchases GET /api/purchases/mine (purchases.read_own): the signed-in student's purchases.
func ListMyPurchases(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	out, err := services.GetMyPurchases(ctx, userID)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to list your purchases")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// ListPurchases GET /api/purchases (purchases.read_all): every purchase. Query: status, category_code,
// limit, offset (limit 0 or absent = no limit).
func ListPurchases(ctx *gin.Context) {
	var filters models.PurchaseFilters
	if err := ctx.ShouldBindQuery(&filters); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	if filters.Limit < 0 || filters.Offset < 0 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: "limit and offset must not be negative"})
		return
	}
	out, err := services.GetPurchases(ctx, filters)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to list purchases")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}
