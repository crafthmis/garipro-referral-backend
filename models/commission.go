package models

// Commission statuses and kinds.
const (
	CommissionStatusHeld     = "held"
	CommissionStatusPayable  = "payable"
	CommissionStatusBatched  = "batched"
	CommissionStatusPaid     = "paid"
	CommissionStatusReversed = "reversed"

	CommissionKindReferral     = "referral"
	CommissionKindRevenueShare = "revenue_share"
	CommissionKindClawback     = "clawback"
)

// Commission is one commission row of an earner. Amounts are KES with two decimals; a clawback is negative.
type Commission struct {
	CommissionID int64   `json:"commission_id"`
	PurchaseID   int64   `json:"purchase_id"`
	Kind         string  `json:"kind"`
	EarnerRole   string  `json:"earner_role"`
	GrossAmount  float64 `json:"gross_amount"`
	WHTAmount    float64 `json:"wht_amount"`
	NetAmount    float64 `json:"net_amount"`
	WHTRate      float64 `json:"wht_rate"`
	Status       string  `json:"status"`
	HoldUntil    *string `json:"hold_until"`
	PayoutID     *int64  `json:"payout_id"`
	PaidAt       *string `json:"paid_at"`
	DateCreated  string  `json:"date_created"`
}

// CommissionTotals are the sums of net_amount by status; Balance = Held + Payable + Batched.
type CommissionTotals struct {
	Held    float64 `json:"held"`
	Payable float64 `json:"payable"`
	Batched float64 `json:"batched"`
	Paid    float64 `json:"paid"`
	Balance float64 `json:"balance"`
}

// MyCommissionsResponse answers GET /commissions/mine.
type MyCommissionsResponse struct {
	Totals      CommissionTotals `json:"totals"`
	Commissions []Commission     `json:"commissions"`
}

// CommissionFilters is the query of GET /commissions. Empty filters mean none; Limit 0 gives the default (50).
type CommissionFilters struct {
	Status string `form:"status"`
	UserID uint   `form:"user_id"`
	Limit  int    `form:"limit"`
	Offset int    `form:"offset"`
}

// CommissionListResponse answers GET /commissions: Count is the total before paging.
type CommissionListResponse struct {
	Commissions []Commission `json:"commissions"`
	Count       int          `json:"count"`
}

// RefundPurchaseRequest is the body of POST /purchases/:id/refund.
type RefundPurchaseRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// RefundPurchaseResult answers a refund: the rows reversed and the clawback rows written.
type RefundPurchaseResult struct {
	Reversed  int `json:"reversed"`
	Clawbacks int `json:"clawbacks"`
}

// PurchaseRefundRow is the database answer of spo_purchase_refund.
type PurchaseRefundRow struct {
	OK        bool   `json:"ok"`
	Reason    string `json:"reason"`
	Reversed  int    `json:"reversed"`
	Clawbacks int    `json:"clawbacks"`
}
