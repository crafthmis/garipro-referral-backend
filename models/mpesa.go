package models

import "time"

// ─── Request DTOs ─────────────────────────────────────────────────────────────

// InitiateMpesaPaymentRequest starts an STK prompt. PurchaseID and Purpose name what is being paid for
// (for example purpose "course_category"); PurchaseID has no foreign key yet. AmountKES is a whole number of
// Kenya Shillings: callers that price a purchase on the server should build the request themselves and
// not trust a client-sent amount.
type InitiateMpesaPaymentRequest struct {
	PhoneNumber string `json:"phone_number" binding:"required"`
	AmountKES   int64  `json:"amount_kes"   binding:"required,min=1"`
	PurchaseID  *int64 `json:"purchase_id"`
	Purpose     string `json:"purpose"` // blank = generic
}

// ResolveMpesaPaymentRequest settles a payment stuck pending: Action is "resolve" (with Receipt) or "dismiss".
type ResolveMpesaPaymentRequest struct {
	Action  string `json:"action"  binding:"required"`
	Receipt string `json:"receipt"`
}

// Resolve actions.
const (
	MpesaResolveActionResolve = "resolve"
	MpesaResolveActionDismiss = "dismiss"
)

// ─── DB result ────────────────────────────────────────────────────────────────

// MpesaPayment maps to a row of public.tbl_mpesa_payment. PhoneNumber is decrypted by the db layer and must be
// masked (auth.MaskMpesaPhone) before it leaves the API.
type MpesaPayment struct {
	PaymentID          int64   `json:"payment_id"`
	CheckoutRequestID  string  `json:"checkout_request_id"`
	MerchantRequestID  *string `json:"merchant_request_id,omitempty"`
	UserID             int64   `json:"user_id"`
	PhoneNumber        string  `json:"phone_number"`
	PurchaseID         *int64  `json:"purchase_id"`
	Purpose            string  `json:"purpose"`
	AmountKES          float64 `json:"amount_kes"`
	Status             string  `json:"status"`
	MpesaReceiptNumber *string `json:"mpesa_receipt_number,omitempty"`
	GatewayMessage     *string `json:"gateway_message,omitempty"`
	Fulfilled          bool    `json:"fulfilled"`
	InitiatedAt        string  `json:"initiated_at"`
	CompletedAt        *string `json:"completed_at,omitempty"`
	DateCreated        string  `json:"date_created"`
	LastUpdated        string  `json:"last_updated"`
}

// ReconcileOutcome records what one reconciliation pass did to a payment (logging only).
type ReconcileOutcome struct {
	CheckoutRequestID string
	PreviousStatus    string
	Fulfilled         bool
}

// StuckPayment is one row of fnc_get_stuck_mpesa_payments. PhoneNumber is decrypted then masked in Go.
type StuckPayment struct {
	PaymentID          int64   `json:"payment_id"`
	Kind               string  `json:"kind"` // payment_pending | payment_unfulfilled
	UserID             int64   `json:"user_id"`
	PhoneNumber        string  `json:"phone_number"`
	PurchaseID         *int64  `json:"purchase_id"`
	Purpose            string  `json:"purpose"`
	AmountKES          float64 `json:"amount_kes"`
	Status             string  `json:"status"`
	MpesaReceiptNumber *string `json:"mpesa_receipt_number,omitempty"`
	MinutesStuck       int     `json:"minutes_stuck"`
	InitiatedAt        string  `json:"initiated_at"`
	CompletedAt        *string `json:"completed_at,omitempty"`
}

// StuckPaymentList is the reply of GET /payments/mpesa/stuck.
type StuckPaymentList struct {
	Items        []StuckPayment `json:"items"`
	AfterSeconds int            `json:"after_seconds"`
}

// ─── Response DTOs ────────────────────────────────────────────────────────────

// InitiateMpesaPaymentResponse is returned once the gateway has answered. Status is "completed" when the customer
// paid and the purchase was delivered, "processing" (HTTP 202) when the money was received but delivery is still
// pending (the reconciler finishes it).
type InitiateMpesaPaymentResponse struct {
	PaymentID         int64   `json:"payment_id"`
	CheckoutRequestID string  `json:"checkout_request_id"`
	AmountKES         float64 `json:"amount_kes"`
	PurchaseID        *int64  `json:"purchase_id,omitempty"`
	Purpose           string  `json:"purpose,omitempty"`
	Message           string  `json:"message"`
	Status            string  `json:"status,omitempty"`
}

// MpesaPaymentFilters is the normalised filter payload of the list.
type MpesaPaymentFilters struct {
	UserID   *int64
	Status   string
	Purpose  string
	DateFrom *time.Time
	DateTo   *time.Time
	Limit    int
	Offset   int
}

// MpesaPaymentListResponse is returned by fnc_get_mpesa_payments.
type MpesaPaymentListResponse struct {
	Payments   []MpesaPayment `json:"payments"`
	TotalCount int            `json:"total_count"`
	Limit      int            `json:"limit"`
	Offset     int            `json:"offset"`
}

// ResolveMpesaPaymentResult is the reply of a settlement.
type ResolveMpesaPaymentResult struct {
	PaymentID int64  `json:"payment_id"`
	Status    string `json:"status"`
}
