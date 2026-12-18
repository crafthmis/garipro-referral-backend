package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// The staff lists page with this default and maximum limit.
const (
	listDefaultLimit = 50
	listMaxLimit     = 200

	// refundReasonMax is the longest refund reason.
	refundReasonMax = 200
)

// pageLimit applies the default (limit 0 or below) and the maximum of the staff lists.
func pageLimit(limit int) int {
	switch {
	case limit <= 0:
		return listDefaultLimit
	case limit > listMaxLimit:
		return listMaxLimit
	}
	return limit
}

func pageOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}

// GetMyCommissions returns the signed-in earner's totals and commission rows, newest first.
func GetMyCommissions(ctx *gin.Context, userID uint) (*models.MyCommissionsResponse, error) {
	var out models.MyCommissionsResponse
	params := []db.OrderedParam{{Name: "p_usr_id", Value: int64(userID)}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_my_commissions", params, &out, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list your commissions: %w", err)
	}
	if out.Commissions == nil {
		out.Commissions = []models.Commission{}
	}
	return &out, nil
}

// GetCommissions lists every commission row (staff), filtered by status and earner.
func GetCommissions(ctx *gin.Context, filters models.CommissionFilters) (*models.CommissionListResponse, error) {
	var status, userID any
	if s := strings.ToLower(strings.TrimSpace(filters.Status)); s != "" {
		status = s
	}
	if filters.UserID > 0 {
		userID = int64(filters.UserID)
	}
	params := []db.OrderedParam{
		{Name: "p_status", Value: status},
		{Name: "p_usr_id", Value: userID},
		{Name: "p_limit", Value: pageLimit(filters.Limit)},
		{Name: "p_offset", Value: pageOffset(filters.Offset)},
	}
	var out models.CommissionListResponse
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_commissions", params, &out, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list commissions: %w", err)
	}
	if out.Commissions == nil {
		out.Commissions = []models.Commission{}
	}
	return &out, nil
}

// RefundPurchase refunds a paid purchase: its held and payable commission rows are reversed and each batched
// or paid row gets a negative clawback row. No money is sent to the student. A purchase that is not paid
// (also a second refund) is 409 purchase_not_paid.
func RefundPurchase(ctx *gin.Context, purchaseID int64, actorID uint, reason string) (*models.RefundPurchaseResult, error) {
	reason = strings.TrimSpace(reason)
	switch {
	case reason == "":
		return nil, singleFieldError("reason", "Give a reason")
	case utf8.RuneCountInString(reason) > refundReasonMax:
		return nil, singleFieldError("reason", "The reason is too long (200 characters at most)")
	}
	params := []db.OrderedParam{
		{Name: "p_purchase_id", Value: purchaseID},
		{Name: "p_reason", Value: reason},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	var row models.PurchaseRefundRow
	if err := callJSONResultProcedure(ctx, "spo_purchase_refund", params, &row); err != nil {
		return nil, fmt.Errorf("failed to refund the purchase: %w", MapCommissionDBError(err))
	}
	if !row.OK {
		switch row.Reason {
		case "not_found":
			return nil, purchaseNotFound()
		case "not_paid":
			return nil, purchaseNotPaid()
		}
		return nil, fmt.Errorf("failed to refund the purchase: unexpected answer %q", row.Reason)
	}
	return &models.RefundPurchaseResult{Reversed: row.Reversed, Clawbacks: row.Clawbacks}, nil
}

// RunCommissionSweep releases the held commission rows whose hold has passed (and whose purchase is still
// paid) and returns how many it released.
func RunCommissionSweep(ctx context.Context) (released int, err error) {
	var n sql.NullInt64
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_commission_sweep", nil, map[string]interface{}{"p_released": &n}); err != nil {
		return 0, fmt.Errorf("failed to run the commission sweep: %w", err)
	}
	return int(n.Int64), nil
}

// scalarJSON reads a function that answers one jsonb value (NULL when there is nothing) into dest. It reports
// whether there was a value.
func scalarJSON(ctx *gin.Context, function string, params []db.OrderedParam, dest interface{}) (bool, error) {
	var raw sql.NullString
	if err := db.CallFunctionWithOptions(ctx, function, params, &raw, db.ResponseOption{ReturnType: db.ReturnTypeScalar}); err != nil {
		return false, err
	}
	if !raw.Valid || strings.TrimSpace(raw.String) == "" || strings.TrimSpace(raw.String) == "null" {
		return false, nil
	}
	if err := json.Unmarshal([]byte(raw.String), dest); err != nil {
		return false, fmt.Errorf("%s returned an unreadable answer: %w", function, err)
	}
	return true, nil
}
