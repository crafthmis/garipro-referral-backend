package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Tuning knobs for the payment flow, all overridable through the environment.
const (
	envReconcileGraceSeconds        = "MPESA_RECONCILE_GRACE_SECONDS"
	envReconcileIntervalSeconds     = "MPESA_RECONCILE_INTERVAL_SECONDS"
	envReconcileBatchLimit          = "MPESA_RECONCILE_BATCH_LIMIT"
	envDuplicateWindowSeconds       = "MPESA_DUPLICATE_WINDOW_SECONDS"
	defaultReconcileGraceSeconds    = 30
	defaultReconcileIntervalSeconds = 60
	defaultReconcileBatchLimit      = 50
	defaultDuplicateWindowSeconds   = 120
)

// Payment statuses.
const (
	MpesaStatusPending   = "pending"
	MpesaStatusCompleted = "completed"
	MpesaStatusFailed    = "failed"
	MpesaStatusCancelled = "cancelled"
)

// ErrPaymentInProgress signals that the caller already has an unresolved STK prompt.
var ErrPaymentInProgress = errors.New("a payment is already in progress")

// PaymentInProgressError carries the existing payment so the client can resume it instead of paying twice.
type PaymentInProgressError struct {
	Existing *models.MpesaPayment
}

func (e *PaymentInProgressError) Error() string {
	return fmt.Sprintf("%v (checkout %s)", ErrPaymentInProgress, e.Existing.CheckoutRequestID)
}

func (e *PaymentInProgressError) Unwrap() error { return ErrPaymentInProgress }

// PaymentDeclinedError means the gateway answered and the customer did not pay (Status failed or cancelled);
// Message is the gateway's own text, safe to show.
type PaymentDeclinedError struct {
	Status  string
	Message string
}

func (e *PaymentDeclinedError) Error() string {
	return fmt.Sprintf("payment %s: %s", e.Status, e.Message)
}

// GatewayUnavailableError means no trustworthy result was obtained. Code is gateway_unavailable (nothing was
// sent), gateway_timeout (no answer in time, the payment stays pending) or payment_unconfirmed (an answer that
// cannot be trusted: amount mismatch, duplicate receipt, not recorded; the payment stays pending).
type GatewayUnavailableError struct {
	Code    string
	Message string
}

func (e *GatewayUnavailableError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// PaymentError is a settlement refusal with an HTTP status and a stable code.
type PaymentError struct {
	Status  int
	Code    string
	Message string
}

func (e *PaymentError) Error() string { return e.Code + ": " + e.Message }

// mpesaEnvInt reads a positive integer setting, falling back when unset or invalid.
func mpesaEnvInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// ─── Seams ────────────────────────────────────────────────────────────────────

// mpesaGatewayFn calls the payment gateway; tests replace it so no real request is ever made.
var mpesaGatewayFn = func(phone string, amountKES int64, reference, description string) (*auth.GatewayPaymentResult, error) {
	return auth.SendGatewayPayment(phone, amountKES, reference, description)
}

// SetMpesaGatewayForTest replaces the gateway call. Tests only; call restore when done.
func SetMpesaGatewayForTest(fn func(phone string, amountKES int64, reference, description string) (*auth.GatewayPaymentResult, error)) (restore func()) {
	old := mpesaGatewayFn
	mpesaGatewayFn = fn
	return func() { mpesaGatewayFn = old }
}

// paymentFulfilmentFn delivers what a completed payment buys (the R2 purchase module registers it). It must be
// idempotent: the reconciler calls it again for a completed payment that was not marked fulfilled. With no hook
// registered there is nothing to deliver and a completed payment is marked fulfilled at once.
var paymentFulfilmentFn func(ctx context.Context, payment *models.MpesaPayment) error

// SetPaymentFulfilmentHook registers the delivery hook (nil removes it). Returns a restore func.
func SetPaymentFulfilmentHook(fn func(ctx context.Context, payment *models.MpesaPayment) error) (restore func()) {
	old := paymentFulfilmentFn
	paymentFulfilmentFn = fn
	return func() { paymentFulfilmentFn = old }
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func newMpesaPaymentReference() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed to generate payment reference: %w", err)
	}
	return "GW-" + hex.EncodeToString(buf), nil
}

// gatewayAuditPayload returns the gateway reply as JSON text for the audit column (nil when none).
func gatewayAuditPayload(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	if json.Valid(raw) {
		return raw
	}
	wrapped, _ := json.Marshal(map[string]string{"raw": string(raw)})
	return wrapped
}

// MaskPhoneForDisplay shows the first 4 and last 3 digits of the local form ("0712 ••• 678").
func MaskPhoneForDisplay(phone string) string {
	p := strings.TrimSpace(phone)
	p = strings.TrimPrefix(p, "+")
	if strings.HasPrefix(p, "254") && len(p) == 12 {
		p = "0" + p[3:]
	}
	if len(p) < 8 {
		return "•••"
	}
	return p[:4] + " ••• " + p[len(p)-3:]
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var phoneOptions = db.ResponseOption{
	ReturnType:                db.ReturnTypeJSON,
	AdditionalEncryptedFields: map[string]bool{"phone_number": true},
}

// ─── Initiate ─────────────────────────────────────────────────────────────────

// InitiateMpesaPayment charges an STK prompt through the payment gateway. The gateway is synchronous: the call
// waits for the customer to pay, cancel or time out. The pending row is saved BEFORE the call (under a temporary
// reference) so the duplicate-window guard sees it; the gateway's ids replace the reference afterwards. The money
// is recorded as completed BEFORE delivery, so a failed delivery is repaired by the reconciler.
func InitiateMpesaPayment(ctx context.Context, req models.InitiateMpesaPaymentRequest, userID uint) (*models.InitiateMpesaPaymentResponse, error) {
	purpose := strings.ToLower(strings.TrimSpace(req.Purpose))
	if purpose == "" {
		purpose = "generic"
	}
	if req.AmountKES < 1 {
		return nil, &PaymentError{Status: http.StatusBadRequest, Code: "invalid_amount", Message: "amount_kes must be at least 1"}
	}
	phone := auth.NormalizeMpesaPhone(req.PhoneNumber)
	maskedPhone := auth.MaskMpesaPhone(phone)
	amountKES := req.AmountKES
	fmt.Printf("[mpesa] initiate payment: user=%d purpose=%s phone=%s\n", userID, purpose, maskedPhone)

	// 0. Refuse a second prompt while an earlier one is unresolved.
	existing, guardErr := GetActivePendingPaymentForUser(ctx, userID, mpesaEnvInt(envDuplicateWindowSeconds, defaultDuplicateWindowSeconds))
	if guardErr != nil {
		// Non-fatal: a guard failure must not block a legitimate payment.
		fmt.Printf("[mpesa] duplicate-payment guard failed for user %d: %v\n", userID, guardErr)
	} else if existing != nil {
		return nil, &PaymentInProgressError{Existing: existing}
	}

	// 1. Save the pending payment under a temporary reference, before the call.
	reference, err := newMpesaPaymentReference()
	if err != nil {
		return nil, err
	}
	var purchaseParam interface{}
	if req.PurchaseID != nil {
		purchaseParam = *req.PurchaseID
	}
	createParams := []db.OrderedParam{
		{Name: "p_checkout_request_id", Value: reference},
		{Name: "p_user_id", Value: int64(userID)},
		{Name: "p_phone", Value: phone},
		{Name: "p_amount_kes", Value: float64(amountKES)},
		{Name: "p_purchase_id", Value: purchaseParam},
		{Name: "p_purpose", Value: purpose},
	}
	if err := db.CallProcedure(ctx, "public.spo_create_mpesa_payment", createParams); err != nil {
		return nil, fmt.Errorf("failed to store pending payment: %w", err)
	}

	// 2. Ask the gateway and wait for the result.
	result, err := mpesaGatewayFn(req.PhoneNumber, amountKES, "GP-"+strings.ToUpper(purpose), "GariPro")
	if err != nil {
		var gwErr *auth.GatewayError
		if errors.As(err, &gwErr) && !gwErr.NotSent {
			// The request may have reached the customer: leave it pending, never claim nothing was charged.
			fmt.Printf("[mpesa] user=%d reference=%s no confirmed answer from gateway, left pending: %v\n", userID, reference, err)
			_ = setMpesaGatewayResult(ctx, reference, "", "", "", "",
				"No confirmed answer from the payment gateway (timed out or connection lost)", nil)
			return nil, &GatewayUnavailableError{
				Code:    "gateway_timeout",
				Message: "We have not received a result from M-Pesa yet. If you were charged, please contact support with your phone number.",
			}
		}
		fmt.Printf("[mpesa] user=%d reference=%s gateway error: %v\n", userID, reference, err)
		_ = setMpesaGatewayResult(ctx, reference, "", "", MpesaStatusFailed, "", "Payment gateway unavailable", nil)
		if gwErr != nil {
			return nil, &GatewayUnavailableError{
				Code:    "gateway_unavailable",
				Message: "The payment service is unavailable right now. Please try again shortly.",
			}
		}
		return nil, fmt.Errorf("payment gateway call failed: %w", err)
	}

	audit := gatewayAuditPayload(auth.RedactMpesaBody(result.Raw))

	switch result.Outcome {
	case auth.GatewayOutcomeCancelled, auth.GatewayOutcomeFailed:
		if err := setMpesaGatewayResult(ctx, reference, result.CheckoutRequestID, result.MerchantRequestID,
			result.Outcome, "", result.Message, audit); err != nil {
			fmt.Printf("[mpesa] failed to record %s result for %s: %v\n", result.Outcome, reference, err)
		}
		return nil, &PaymentDeclinedError{Status: result.Outcome, Message: result.Message}
	case auth.GatewayOutcomePaid:
		// continue below
	default:
		// A reply that does not prove the payment either way. Never guess.
		fmt.Printf("[mpesa] SECURITY WARNING: unconfirmed gateway reply: user=%d reference=%s phone=%s code=%q receipt=%q, left pending\n",
			userID, reference, maskedPhone, result.Code, result.Receipt)
		_ = setMpesaGatewayResult(ctx, reference, result.CheckoutRequestID, result.MerchantRequestID,
			"", result.Receipt, "Gateway reply could not be confirmed", audit)
		return nil, &GatewayUnavailableError{
			Code:    "payment_unconfirmed",
			Message: "Your payment could not be confirmed automatically. Please contact support.",
		}
	}

	// 3. Paid. The gateway must report an amount equal to what we asked for.
	if !result.HasAmount || math.Abs(result.Amount-float64(amountKES)) > 0.001 {
		reason := fmt.Sprintf("Amount mismatch: expected %d, gateway reported %v", amountKES, result.Amount)
		if !result.HasAmount {
			reason = fmt.Sprintf("Paid reply without an amount: expected %d", amountKES)
		}
		fmt.Printf("[mpesa] SECURITY WARNING: %s: user=%d reference=%s phone=%s receipt=%s, left pending\n",
			reason, userID, reference, maskedPhone, result.Receipt)
		_ = setMpesaGatewayResult(ctx, reference, result.CheckoutRequestID, result.MerchantRequestID,
			"", "", reason, audit)
		return nil, &GatewayUnavailableError{
			Code:    "payment_unconfirmed",
			Message: "Your payment could not be confirmed automatically. Please contact support with M-Pesa receipt " + result.Receipt + ".",
		}
	}

	// 4. Record ids and receipt and mark completed BEFORE delivery (the money is accounted for from here on).
	// A receipt already on another payment is refused by the unique index (one row per receipt).
	receipt := result.Receipt
	currentID := reference
	err = setMpesaGatewayResult(ctx, reference, result.CheckoutRequestID, result.MerchantRequestID,
		MpesaStatusCompleted, receipt, result.Message, audit)
	if err != nil && !isUniqueViolation(err) {
		fmt.Printf("[mpesa] user=%d reference=%s failed to record gateway ids, retrying without them: %v\n", userID, reference, err)
		err = setMpesaGatewayResult(ctx, reference, "", "", MpesaStatusCompleted, receipt, result.Message, audit)
	} else if err == nil && result.CheckoutRequestID != "" {
		currentID = result.CheckoutRequestID
	}
	if err != nil {
		if isUniqueViolation(err) {
			fmt.Printf("[mpesa] SECURITY WARNING: duplicate receipt %s: user=%d reference=%s, left pending\n", receipt, userID, reference)
			_ = setMpesaGatewayResult(ctx, reference, "", "", "", "", "Duplicate M-Pesa receipt", nil)
			return nil, &GatewayUnavailableError{
				Code:    "payment_unconfirmed",
				Message: "Your payment could not be confirmed automatically. Please contact support with M-Pesa receipt " + receipt + ".",
			}
		}
		fmt.Printf("[mpesa] SECURITY WARNING: PAID BUT NOT RECORDED: user=%d reference=%s phone=%s receipt=%s: %v\n",
			userID, reference, maskedPhone, receipt, err)
		return nil, &GatewayUnavailableError{
			Code:    "payment_unconfirmed",
			Message: "Your payment was received (M-Pesa receipt " + receipt + ") but we could not record it. Please contact support and quote this receipt number.",
		}
	}

	resp := &models.InitiateMpesaPaymentResponse{
		CheckoutRequestID: currentID,
		AmountKES:         float64(amountKES),
		PurchaseID:        req.PurchaseID,
		Purpose:           purpose,
	}
	payment, err := GetMpesaPaymentStatus(ctx, currentID)
	if err != nil || payment == nil {
		fmt.Printf("[mpesa] user=%d checkout_id=%s paid, could not reload the payment (reconciler will deliver): %v\n", userID, currentID, err)
		resp.Status = "processing"
		resp.Message = "Payment received. Your purchase is being prepared."
		return resp, nil
	}
	resp.PaymentID = payment.PaymentID

	// 5. Deliver (one retry in place, then the reconciler).
	derr := fulfilPayment(ctx, payment)
	if derr != nil {
		time.Sleep(500 * time.Millisecond)
		derr = fulfilPayment(ctx, payment)
	}
	if derr != nil {
		fmt.Printf("[mpesa] user=%d checkout_id=%s paid, delivery failed (reconciler will retry): %v\n", userID, currentID, derr)
		resp.Status = "processing"
		resp.Message = "Payment received. Your purchase is being prepared."
		return resp, nil
	}
	resp.Status = MpesaStatusCompleted
	resp.Message = "Payment received."
	return resp, nil
}

// fulfilPayment runs the delivery hook (when set) and marks the payment fulfilled. Both steps are idempotent.
func fulfilPayment(ctx context.Context, payment *models.MpesaPayment) error {
	if paymentFulfilmentFn != nil {
		if err := paymentFulfilmentFn(ctx, payment); err != nil {
			return err
		}
	}
	var marked bool
	params := []db.OrderedParam{{Name: "p_payment_id", Value: payment.PaymentID}}
	if err := db.CallProcedureWithMultipleResults(ctx, "public.spo_mark_mpesa_payment_fulfilled", params, map[string]interface{}{"out_marked": &marked}); err != nil {
		return fmt.Errorf("failed to mark payment fulfilled: %w", err)
	}
	return nil
}

// setMpesaGatewayResult records the gateway's answer on a payment row. Empty strings mean "leave as it is".
func setMpesaGatewayResult(ctx context.Context, reference, checkoutRequestID, merchantRequestID, status, receipt, message string, payload []byte) error {
	nullable := func(v string) interface{} {
		if v == "" {
			return nil
		}
		return v
	}
	var payloadParam interface{}
	if payload != nil {
		payloadParam = string(payload)
	}
	params := []db.OrderedParam{
		{Name: "p_reference", Value: reference},
		{Name: "p_checkout_request_id", Value: nullable(checkoutRequestID)},
		{Name: "p_merchant_request_id", Value: nullable(merchantRequestID)},
		{Name: "p_status", Value: nullable(status)},
		{Name: "p_mpesa_receipt_number", Value: nullable(receipt)},
		{Name: "p_gateway_message", Value: nullable(message)},
		{Name: "p_payload", Value: payloadParam},
	}
	if err := db.CallProcedure(ctx, "public.spo_set_mpesa_gateway_result", params); err != nil {
		return fmt.Errorf("failed to record gateway result: %w", err)
	}
	return nil
}

// ─── Reads ────────────────────────────────────────────────────────────────────

// GetMpesaPaymentStatus returns the payment for a checkout id (or the temporary reference it was created with),
// or (nil, nil) when none. A pure read: never calls the gateway, never writes. The phone is decrypted here and
// must be masked by the caller before it is returned to a client.
func GetMpesaPaymentStatus(ctx context.Context, checkoutRequestID string) (*models.MpesaPayment, error) {
	params := []db.OrderedParam{{Name: "p_checkout_request_id", Value: checkoutRequestID}}
	var payment models.MpesaPayment
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_mpesa_payment", params, &payment, phoneOptions); err != nil {
		return nil, fmt.Errorf("failed to fetch payment: %w", err)
	}
	if payment.CheckoutRequestID == "" {
		return nil, nil
	}
	return &payment, nil
}

// GetActivePendingPaymentForUser returns the user's most recent unresolved payment inside the window, or (nil, nil).
func GetActivePendingPaymentForUser(ctx context.Context, userID uint, windowSeconds int) (*models.MpesaPayment, error) {
	params := []db.OrderedParam{
		{Name: "p_user_id", Value: int64(userID)},
		{Name: "p_window_seconds", Value: windowSeconds},
	}
	var payment models.MpesaPayment
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_active_pending_payment_for_user", params, &payment, phoneOptions); err != nil {
		return nil, fmt.Errorf("failed to check for an in-flight payment: %w", err)
	}
	if payment.CheckoutRequestID == "" {
		return nil, nil
	}
	return &payment, nil
}

// GetMpesaPayments returns a page of payments (phone masked). A nil filters.UserID lists every user: the
// controller restricts a non-admin to their own.
func GetMpesaPayments(ctx context.Context, filters models.MpesaPaymentFilters) (*models.MpesaPaymentListResponse, error) {
	var userParam, statusParam, purposeParam interface{}
	if filters.UserID != nil {
		userParam = *filters.UserID
	}
	if filters.Status != "" {
		statusParam = filters.Status
	}
	if filters.Purpose != "" {
		purposeParam = filters.Purpose
	}
	params := []db.OrderedParam{
		{Name: "p_user_id", Value: userParam},
		{Name: "p_status", Value: statusParam},
		{Name: "p_purpose", Value: purposeParam},
		{Name: "p_date_from", Value: filters.DateFrom},
		{Name: "p_date_to", Value: filters.DateTo},
		{Name: "p_limit", Value: filters.Limit},
		{Name: "p_offset", Value: filters.Offset},
	}
	var response models.MpesaPaymentListResponse
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_mpesa_payments", params, &response, phoneOptions); err != nil {
		return nil, fmt.Errorf("failed to fetch payments: %w", err)
	}
	if response.Payments == nil {
		response.Payments = []models.MpesaPayment{}
	}
	for i := range response.Payments {
		response.Payments[i].PhoneNumber = MaskPhoneForDisplay(response.Payments[i].PhoneNumber)
	}
	return &response, nil
}

// ─── Reconcile ────────────────────────────────────────────────────────────────

// ListReconcilableMpesaPayments returns completed payments that were never delivered.
func ListReconcilableMpesaPayments(ctx context.Context, graceSeconds, limit int) ([]models.MpesaPayment, error) {
	params := []db.OrderedParam{
		{Name: "p_grace_seconds", Value: graceSeconds},
		{Name: "p_limit", Value: limit},
	}
	var payments []models.MpesaPayment
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_reconcilable_mpesa_payments", params, &payments, phoneOptions); err != nil {
		return nil, fmt.Errorf("failed to list reconcilable payments: %w", err)
	}
	return payments, nil
}

// ReconcileMpesaPayment repairs one payment: a completed payment that was not delivered is delivered and marked
// fulfilled. Anything else is left untouched (the gateway has no lookup to ask about a pending payment). Safe to
// call repeatedly: delivery and the fulfilled mark are idempotent.
func ReconcileMpesaPayment(ctx context.Context, payment *models.MpesaPayment) (*models.ReconcileOutcome, error) {
	outcome := &models.ReconcileOutcome{
		CheckoutRequestID: payment.CheckoutRequestID,
		PreviousStatus:    payment.Status,
		Fulfilled:         payment.Fulfilled,
	}
	if payment.Status != MpesaStatusCompleted || payment.Fulfilled {
		return outcome, nil
	}
	if err := fulfilPayment(ctx, payment); err != nil {
		return nil, fmt.Errorf("delivery recovery failed for %s: %w", payment.CheckoutRequestID, err)
	}
	outcome.Fulfilled = true
	return outcome, nil
}

// ─── Resolve ──────────────────────────────────────────────────────────────────

// MapMpesaResolveDBError turns the SQLSTATEs of spo_resolve_mpesa_payment into PaymentErrors; anything else is
// returned unchanged.
func MapMpesaResolveDBError(err error) error {
	var pgErr *pgconn.PgError
	if err == nil || !errors.As(err, &pgErr) {
		return err
	}
	switch {
	case pgErr.Code == "P0404" && pgErr.Message == "payment_not_found":
		return &PaymentError{Status: http.StatusNotFound, Code: "payment_not_found", Message: "That payment was not found"}
	case pgErr.Code == "P0409" && pgErr.Message == "payment_not_pending":
		return &PaymentError{Status: http.StatusConflict, Code: "payment_not_pending", Message: "Only a payment that is still pending can be settled"}
	case pgErr.Code == "P0409" && pgErr.Message == "receipt_taken":
		return &PaymentError{Status: http.StatusConflict, Code: "receipt_taken", Message: "That M-Pesa receipt already settles another payment"}
	case pgErr.Code == "22023" && pgErr.Message == "invalid_receipt":
		return &PaymentError{Status: http.StatusUnprocessableEntity, Code: "invalid_receipt", Message: "The M-Pesa receipt must be 6 to 20 letters or digits"}
	case pgErr.Code == "22023" && pgErr.Message == "invalid_action":
		return &PaymentError{Status: http.StatusUnprocessableEntity, Code: "invalid_action", Message: "The action must be resolve or dismiss"}
	}
	return err
}

// ResolveMpesaPayment settles a payment stuck pending. Admin only: the route gate decides, actorID is recorded
// nowhere but logged. "resolve" stores the receipt and completes the payment, then the delivery runs through the
// reconciler path; "dismiss" cancels it.
func ResolveMpesaPayment(ctx context.Context, paymentID int64, actorID uint, req models.ResolveMpesaPaymentRequest) (*models.ResolveMpesaPaymentResult, error) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != models.MpesaResolveActionResolve && action != models.MpesaResolveActionDismiss {
		return nil, &PaymentError{Status: http.StatusUnprocessableEntity, Code: "invalid_action", Message: "The action must be resolve or dismiss"}
	}
	var receipt interface{}
	if r := strings.TrimSpace(req.Receipt); r != "" {
		receipt = r
	}
	params := []db.OrderedParam{
		{Name: "p_payment_id", Value: paymentID},
		{Name: "p_action", Value: action},
		{Name: "p_receipt", Value: receipt},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	if err := db.CallProcedure(ctx, "public.spo_resolve_mpesa_payment", params); err != nil {
		return nil, MapMpesaResolveDBError(err)
	}
	fmt.Printf("[mpesa] payment %d settled (%s) by user %d\n", paymentID, action, actorID)
	status := MpesaStatusCancelled
	if action == models.MpesaResolveActionResolve {
		status = MpesaStatusCompleted
	}
	return &models.ResolveMpesaPaymentResult{PaymentID: paymentID, Status: status}, nil
}
