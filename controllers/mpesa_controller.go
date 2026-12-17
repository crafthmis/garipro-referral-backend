package controllers

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// InitiatePayment starts an STK prompt through the payment gateway.
// POST /payments/mpesa/initiate
//
// The payment is synchronous: this call returns only once the customer has paid, cancelled or timed out, so it
// can take up to MPESA_GATEWAY_TIMEOUT_SECONDS.
//   - 200  paid and delivered (data.status "completed")
//   - 202  paid, delivery still pending (data.status "processing"; the reconciler finishes it)
//   - 402  not paid: error "payment_cancelled" or "payment_failed", message = gateway text
//   - 409  an earlier payment is still in progress (payment_in_progress)
//   - 502  no trustworthy result: gateway_unavailable, gateway_timeout or payment_unconfirmed
func InitiatePayment(ctx *gin.Context) {
	var req models.InitiateMpesaPaymentRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	userID := ctx.GetUint("user_id")

	result, err := services.InitiateMpesaPayment(ctx, req, userID)
	if err != nil {
		var inProgress *services.PaymentInProgressError
		if errors.As(err, &inProgress) {
			ctx.JSON(http.StatusConflict, models.APIResponse{
				Success: false,
				Error:   "payment_in_progress",
				Message: "An earlier payment is still awaiting confirmation from M-Pesa.",
				Data: models.InitiateMpesaPaymentResponse{
					PaymentID:         inProgress.Existing.PaymentID,
					CheckoutRequestID: inProgress.Existing.CheckoutRequestID,
					AmountKES:         inProgress.Existing.AmountKES,
					Message:           "Resuming the payment already awaiting confirmation",
				},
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
		log.Printf("[MpesaInitiate] user=%d failed: %v", userID, err)
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to initiate payment", Message: err.Error()})
		return
	}

	if result.Status == services.MpesaStatusCompleted {
		ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result, Message: result.Message})
		return
	}
	ctx.JSON(http.StatusAccepted, models.APIResponse{Success: true, Data: result, Message: result.Message})
}

// GetPaymentStatus returns one payment by checkout id (or the temporary reference it was created with).
// GET /payments/mpesa/status/:checkoutRequestId
// A pure read. A payment of another user is answered 404 unless the caller is an admin.
func GetPaymentStatus(ctx *gin.Context) {
	payment, err := services.GetMpesaPaymentStatus(ctx, ctx.Param("checkoutRequestId"))
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to fetch payment", Message: err.Error()})
		return
	}
	if payment == nil || (!isAdmin(ctx) && uint(payment.UserID) != ctx.GetUint("user_id")) {
		ctx.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Payment not found"})
		return
	}
	payment.PhoneNumber = services.MaskPhoneForDisplay(payment.PhoneNumber)
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: payment})
}

// ListMyPayments lists the caller's own payments.
// GET /payments/mpesa/mine
func ListMyPayments(ctx *gin.Context) {
	filters, err := parseMpesaPaymentFilters(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query parameters", Message: err.Error()})
		return
	}
	uid := int64(ctx.GetUint("user_id"))
	filters.UserID = &uid
	respondPaymentList(ctx, filters)
}

// ListPayments lists every payment (admin gate on the route).
// GET /payments/mpesa/
func ListPayments(ctx *gin.Context) {
	filters, err := parseMpesaPaymentFilters(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query parameters", Message: err.Error()})
		return
	}
	if raw := strings.TrimSpace(ctx.Query("user_id")); raw != "" {
		id, perr := strconv.ParseInt(raw, 10, 64)
		if perr != nil || id < 1 {
			ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid user_id"})
			return
		}
		filters.UserID = &id
	}
	respondPaymentList(ctx, filters)
}

func respondPaymentList(ctx *gin.Context, filters models.MpesaPaymentFilters) {
	result, err := services.GetMpesaPayments(ctx, filters)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to fetch payments", Message: err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result})
}

// ResolvePayment settles a payment stuck pending (admin gate on the route).
// POST /payments/mpesa/:paymentId/resolve  {action: "resolve"|"dismiss", receipt?}
func ResolvePayment(ctx *gin.Context) {
	paymentID, err := strconv.ParseInt(ctx.Param("paymentId"), 10, 64)
	if err != nil || paymentID < 1 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid paymentId"})
		return
	}
	var req models.ResolveMpesaPaymentRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	result, err := services.ResolveMpesaPayment(ctx, paymentID, ctx.GetUint("user_id"), req)
	if err != nil {
		var pe *services.PaymentError
		if errors.As(err, &pe) {
			ctx.JSON(pe.Status, models.APIResponse{Success: false, Error: pe.Code, Message: pe.Message})
			return
		}
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to settle payment", Message: err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: result, Message: "Payment settled"})
}

// ListStuckPayments lists payments that need a person (admin gate on the route).
// GET /payments/mpesa/stuck
func ListStuckPayments(ctx *gin.Context) {
	list, err := services.GetStuckPayments(ctx)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to fetch stuck payments", Message: err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

func isAdmin(ctx *gin.Context) bool {
	return ctx.GetString("role") == "admin"
}

// parseMpesaPaymentFilters reads status, purpose, date_from, date_to (YYYY-MM-DD), limit and offset.
func parseMpesaPaymentFilters(ctx *gin.Context) (models.MpesaPaymentFilters, error) {
	f := models.MpesaPaymentFilters{
		Status:  strings.ToLower(strings.TrimSpace(ctx.Query("status"))),
		Purpose: strings.ToLower(strings.TrimSpace(ctx.Query("purpose"))),
		Limit:   50,
	}
	switch f.Status {
	case "", services.MpesaStatusPending, services.MpesaStatusCompleted, services.MpesaStatusFailed, services.MpesaStatusCancelled:
	default:
		return f, errors.New("status must be pending, completed, failed or cancelled")
	}
	if raw := ctx.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			return f, errors.New("limit must be a whole number from 1 to 200")
		}
		f.Limit = n
	}
	if raw := ctx.Query("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return f, errors.New("offset must be a whole number from 0")
		}
		f.Offset = n
	}
	if raw := ctx.Query("date_from"); raw != "" {
		t, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return f, errors.New("date_from must be YYYY-MM-DD")
		}
		f.DateFrom = &t
	}
	if raw := ctx.Query("date_to"); raw != "" {
		t, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return f, errors.New("date_to must be YYYY-MM-DD")
		}
		end := t.AddDate(0, 0, 1) // the whole end day is included
		f.DateTo = &end
	}
	return f, nil
}
