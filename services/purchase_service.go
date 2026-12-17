package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// callJSONResultProcedure calls a stored procedure that hands its answer back in one OUT parameter p_result
// (jsonb) and decodes it into dest.
func callJSONResultProcedure(ctx context.Context, name string, params []db.OrderedParam, dest interface{}) error {
	var raw sql.NullString
	if err := db.CallProcedureWithMultipleResults(ctx, name, params, map[string]interface{}{"p_result": &raw}); err != nil {
		return err
	}
	if !raw.Valid || raw.String == "" {
		return fmt.Errorf("%s returned no result", name)
	}
	return json.Unmarshal([]byte(raw.String), dest)
}

// StartPurchase starts the purchase of a licence category for the signed-in student and charges it through
// M-Pesa. The amount comes from the database (spo_purchase_start), never from the client. When the payment
// is declined, cancelled or failed the purchase is marked failed before the payment error is returned, so the
// student can try again. A payment that is left pending (timeout, unconfirmed reply) keeps the purchase
// pending: the reconciler or a staff settlement finishes it through the fulfilment hook.
func StartPurchase(ctx *gin.Context, userID uint, req models.StartPurchaseRequest) (*models.StartPurchaseResult, error) {
	category := strings.ToLower(strings.TrimSpace(req.CategoryCode))
	phone := strings.TrimSpace(req.Phone)
	if phone == "" {
		return nil, singleFieldError("phone", "Give the M-Pesa phone number")
	}

	params := []db.OrderedParam{
		{Name: "p_user_id", Value: int64(userID)},
		{Name: "p_category_code", Value: category},
	}
	var start models.PurchaseStartRow
	if err := callJSONResultProcedure(ctx, "spo_purchase_start", params, &start); err != nil {
		return nil, fmt.Errorf("failed to start the purchase: %w", MapPurchaseDBError(err))
	}
	if start.PurchaseID <= 0 {
		return nil, fmt.Errorf("failed to start the purchase: the database did not return an id")
	}

	purchaseID := start.PurchaseID
	payment, err := InitiateMpesaPayment(ctx, models.InitiateMpesaPaymentRequest{
		PhoneNumber: phone,
		AmountKES:   int64(start.Amount + 0.5), // the price is a whole number of shillings
		PurchaseID:  &purchaseID,
		Purpose:     models.PaymentPurposeCourseCategory,
	}, userID)
	if err != nil {
		if paymentLeftPending(err) {
			return nil, err
		}
		if ferr := markPurchaseFailed(ctx, purchaseID); ferr != nil {
			fmt.Printf("[purchase] could not mark purchase %d failed: %v\n", purchaseID, ferr)
		}
		return nil, err
	}
	return &models.StartPurchaseResult{PurchaseID: purchaseID, Amount: start.Amount, Payment: payment}, nil
}

// paymentLeftPending reports whether the payment may still be charged: no answer in time or an unconfirmed
// reply. The purchase must stay pending then.
func paymentLeftPending(err error) bool {
	var unavailable *GatewayUnavailableError
	if errors.As(err, &unavailable) {
		return unavailable.Code == "gateway_timeout" || unavailable.Code == "payment_unconfirmed"
	}
	return false
}

func markPurchaseFailed(ctx context.Context, purchaseID int64) error {
	return db.CallProcedure(ctx, "spo_purchase_mark_failed", []db.OrderedParam{{Name: "p_purchase_id", Value: purchaseID}})
}

func markPurchasePaid(ctx context.Context, purchaseID, paymentID int64) error {
	return db.CallProcedure(ctx, "spo_purchase_mark_paid", []db.OrderedParam{
		{Name: "p_purchase_id", Value: purchaseID},
		{Name: "p_mpesa_payment_id", Value: paymentID},
	})
}

// RegisterPurchaseFulfilmentHook registers the delivery hook of the payment flow: a completed course
// category payment marks its purchase paid, a failed or cancelled one marks it failed. Both procedures are
// idempotent, so the reconciler may run the hook again.
func RegisterPurchaseFulfilmentHook() {
	SetPaymentFulfilmentHook(func(ctx context.Context, payment *models.MpesaPayment) error {
		if payment == nil || payment.Purpose != models.PaymentPurposeCourseCategory || payment.PurchaseID == nil {
			return nil
		}
		switch payment.Status {
		case MpesaStatusCompleted:
			if err := markPurchasePaid(ctx, *payment.PurchaseID, payment.PaymentID); err != nil {
				return fmt.Errorf("failed to mark purchase %d paid: %w", *payment.PurchaseID, err)
			}
		case MpesaStatusFailed, MpesaStatusCancelled:
			if err := markPurchaseFailed(ctx, *payment.PurchaseID); err != nil {
				return fmt.Errorf("failed to mark purchase %d failed: %w", *payment.PurchaseID, err)
			}
		}
		return nil
	})
}

// GetMyPurchases lists the signed-in student's own purchases.
func GetMyPurchases(ctx *gin.Context, userID uint) (*models.PurchaseListResponse, error) {
	var rows []models.Purchase
	params := []db.OrderedParam{{Name: "p_user_id", Value: int64(userID)}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_my_purchases", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list your purchases: %w", err)
	}
	return purchaseList(rows), nil
}

// GetPurchases lists every purchase (staff), filtered by status and category; limit 0 = no limit.
func GetPurchases(ctx *gin.Context, filters models.PurchaseFilters) (*models.PurchaseListResponse, error) {
	var status, category any
	if s := strings.ToLower(strings.TrimSpace(filters.Status)); s != "" {
		status = s
	}
	if c := strings.ToLower(strings.TrimSpace(filters.CategoryCode)); c != "" {
		category = c
	}
	params := []db.OrderedParam{
		{Name: "p_status", Value: status},
		{Name: "p_category_code", Value: category},
		{Name: "p_limit", Value: filters.Limit},
		{Name: "p_offset", Value: filters.Offset},
	}
	var rows []models.Purchase
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_purchases", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list purchases: %w", err)
	}
	return purchaseList(rows), nil
}

func purchaseList(rows []models.Purchase) *models.PurchaseListResponse {
	if rows == nil {
		rows = []models.Purchase{}
	}
	return &models.PurchaseListResponse{Purchases: rows, Count: len(rows)}
}
