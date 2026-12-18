package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

func pagingQuery(ctx *gin.Context) (models.PagingFilters, bool) {
	var filters models.PagingFilters
	if err := ctx.ShouldBindQuery(&filters); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return filters, false
	}
	if filters.Limit < 0 || filters.Offset < 0 {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: "limit and offset must not be negative"})
		return filters, false
	}
	return filters, true
}

// GetMyPayoutDetails GET /api/payout-details/mine (payout_details.manage_own): data is null before the first save.
func GetMyPayoutDetails(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	out, err := services.GetMyPayoutDetails(ctx, userID)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to get your payout details")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// SaveMyPayoutDetails PUT /api/payout-details/mine (payout_details.manage_own): save the M-Pesa number and KRA PIN.
// Answers 200 with data { number_changed }; 422 validation_failed with data.fields.
func SaveMyPayoutDetails(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.SavePayoutDetailsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.SavePayoutDetails(ctx, userID, req)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to save your payout details")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Payout details saved"})
}

// ListPayoutDetails GET /api/payout-details (payouts.read_all): query limit, offset.
func ListPayoutDetails(ctx *gin.Context) {
	filters, ok := pagingQuery(ctx)
	if !ok {
		return
	}
	out, err := services.ListPayoutDetails(ctx, filters)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to list payout details")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// VerifyPayoutDetails POST /api/payout-details/:userId/verify (payouts.manage).
func VerifyPayoutDetails(ctx *gin.Context) {
	actorID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	userID, ok := questionPathID(ctx, "userId")
	if !ok {
		return
	}
	if err := services.VerifyPayoutDetails(ctx, userID, actorID); err != nil {
		RespondCommissionError(ctx, err, "Failed to verify the payout details")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Payout details verified"})
}

// ListPayoutBatches GET /api/payouts/batches (payouts.read_all): query limit, offset.
func ListPayoutBatches(ctx *gin.Context) {
	filters, ok := pagingQuery(ctx)
	if !ok {
		return
	}
	out, err := services.ListPayoutBatches(ctx, filters)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to list payout batches")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// GetPayoutBatch GET /api/payouts/batches/:id (payouts.read_all); 404 batch_not_found.
func GetPayoutBatch(ctx *gin.Context) {
	batchID, ok := pathInt64(ctx, "id")
	if !ok {
		return
	}
	out, err := services.GetPayoutBatch(ctx, batchID)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to get the payout batch")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// GetPayoutWHTSchedule GET /api/payouts/batches/:id/wht-schedule (payouts.read_all); 404 batch_not_found.
func GetPayoutWHTSchedule(ctx *gin.Context) {
	batchID, ok := pathInt64(ctx, "id")
	if !ok {
		return
	}
	out, err := services.GetPayoutWHTSchedule(ctx, batchID)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to get the withholding tax schedule")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// MarkPayoutPaid POST /api/payouts/:id/mark-paid (payouts.manage). Errors: 404 payout_not_found,
// 409 payout_not_pending, 409 reference_taken, 422 validation_failed.
func MarkPayoutPaid(ctx *gin.Context) {
	actorID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	payoutID, ok := pathInt64(ctx, "id")
	if !ok {
		return
	}
	var req models.MarkPayoutPaidRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	if err := services.MarkPayoutPaid(ctx, payoutID, actorID, req); err != nil {
		RespondCommissionError(ctx, err, "Failed to mark the payout paid")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Payout marked paid"})
}

// MarkPayoutFailed POST /api/payouts/:id/mark-failed (payouts.manage). Errors: 404 payout_not_found,
// 409 payout_not_pending, 422 validation_failed.
func MarkPayoutFailed(ctx *gin.Context) {
	actorID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	payoutID, ok := pathInt64(ctx, "id")
	if !ok {
		return
	}
	var req models.MarkPayoutFailedRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	if err := services.MarkPayoutFailed(ctx, payoutID, actorID, req); err != nil {
		RespondCommissionError(ctx, err, "Failed to mark the payout failed")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Payout marked failed"})
}

// GetPayoutsPaused GET /api/payouts/pause (payouts.read_all): data { paused }.
func GetPayoutsPaused(ctx *gin.Context) {
	paused, err := services.GetPayoutsPaused(ctx)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to read the payout switch")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: models.PayoutsPausedResponse{Paused: paused}})
}

// SetPayoutsPaused PUT /api/payouts/pause (payouts.manage): body { paused }, answers { paused }.
func SetPayoutsPaused(ctx *gin.Context) {
	actorID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.PayoutsPausedRequest
	if err := ctx.ShouldBindJSON(&req); err != nil || req.Paused == nil {
		msg := "paused is required"
		if err != nil {
			msg = err.Error()
		}
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: msg})
		return
	}
	paused, err := services.SetPayoutsPaused(ctx, actorID, *req.Paused)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to set the payout switch")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: models.PayoutsPausedResponse{Paused: paused}})
}

// GetPayoutSchedule GET /api/payouts/schedule (payouts.read_all): data { period, weekday, month_day, hour, next_run_date }.
func GetPayoutSchedule(ctx *gin.Context) {
	out, err := services.GetPayoutSchedule(ctx)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to read the payout schedule")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}

// SetPayoutSchedule PUT /api/payouts/schedule (payouts.manage): body { period, weekday, month_day }, answers the schedule.
func SetPayoutSchedule(ctx *gin.Context) {
	actorID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.PayoutScheduleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.SetPayoutSchedule(ctx, actorID, req)
	if err != nil {
		RespondCommissionError(ctx, err, "Failed to save the payout schedule")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out})
}
