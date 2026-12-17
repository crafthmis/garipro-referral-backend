package services

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Advisory lock keys: one pass at a time across application instances. Arbitrary but stable.
const (
	reconcilerAdvisoryLockKey int64 = 7310000001
	stuckWatchLockKey         int64 = 7310000002
)

// Stuck-payment watcher settings.
const (
	envMpesaStuckAfterSeconds     = "MPESA_STUCK_AFTER_SECONDS"
	envMpesaStuckWatchIntervalSec = "MPESA_STUCK_WATCH_INTERVAL_SECONDS"
	envPlatformAlertEmail         = "PLATFORM_ALERT_EMAIL"

	defaultMpesaStuckAfterSeconds     = 900
	defaultMpesaStuckWatchIntervalSec = 300
	minMpesaStuckWatchIntervalSec     = 60
)

// stuckAlertSendFn sends the alert email. It is nil until the application registers a sender (for example the
// auth package's email sender), in which case the watcher only logs.
var stuckAlertSendFn func(to, subject, body string) error

// SetStuckAlertSender registers the alert email sender. Returns a restore func.
func SetStuckAlertSender(fn func(to, subject, body string) error) (restore func()) {
	old := stuckAlertSendFn
	stuckAlertSendFn = fn
	return func() { stuckAlertSendFn = old }
}

// MpesaStuckAfterSeconds is how long a payment may stay pending (or paid and undelivered) before it is stuck.
func MpesaStuckAfterSeconds() int {
	return mpesaEnvInt(envMpesaStuckAfterSeconds, defaultMpesaStuckAfterSeconds)
}

// MpesaStuckWatchInterval reads MPESA_STUCK_WATCH_INTERVAL_SECONDS (default 300, minimum 60).
func MpesaStuckWatchInterval() time.Duration {
	secs := mpesaEnvInt(envMpesaStuckWatchIntervalSec, defaultMpesaStuckWatchIntervalSec)
	if secs < minMpesaStuckWatchIntervalSec {
		secs = minMpesaStuckWatchIntervalSec
	}
	return time.Duration(secs) * time.Second
}

// ─── Reconciler ───────────────────────────────────────────────────────────────

// StartMpesaReconciler runs the background reconciliation sweep until ctx is cancelled. It only repairs
// payments marked completed that were never delivered; it never touches pending payments. Blocking: launch it in
// its own goroutine from main.
func StartMpesaReconciler(ctx context.Context) {
	interval := time.Duration(mpesaEnvInt(envReconcileIntervalSeconds, defaultReconcileIntervalSeconds)) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	log.Printf("[mpesa-reconciler] started (interval %s, grace %ds)", interval,
		mpesaEnvInt(envReconcileGraceSeconds, defaultReconcileGraceSeconds))
	for {
		select {
		case <-ctx.Done():
			log.Println("[mpesa-reconciler] stopped")
			return
		case <-ticker.C:
			RunReconcileSweep(ctx)
		}
	}
}

// RunReconcileSweep performs one pass. Errors are logged and swallowed.
func RunReconcileSweep(ctx context.Context) {
	conn, acquired, err := acquireAdvisoryLock(ctx, reconcilerAdvisoryLockKey)
	if err != nil {
		log.Printf("[mpesa-reconciler] advisory lock check failed: %v", err)
		return
	}
	if !acquired {
		return
	}
	defer releaseAdvisoryLock(ctx, conn, reconcilerAdvisoryLockKey)

	payments, err := ListReconcilableMpesaPayments(ctx,
		mpesaEnvInt(envReconcileGraceSeconds, defaultReconcileGraceSeconds),
		mpesaEnvInt(envReconcileBatchLimit, defaultReconcileBatchLimit))
	if err != nil {
		log.Printf("[mpesa-reconciler] %v", err)
		return
	}
	if len(payments) == 0 {
		return
	}
	log.Printf("[mpesa-reconciler] reconciling %d payment(s)", len(payments))
	for i := range payments {
		outcome, err := ReconcileMpesaPayment(ctx, &payments[i])
		if err != nil {
			log.Printf("[mpesa-reconciler] %s: %v", payments[i].CheckoutRequestID, err)
			continue
		}
		if outcome.Fulfilled {
			log.Printf("[mpesa-reconciler] %s: delivered", outcome.CheckoutRequestID)
		}
	}
}

// ─── Stuck watcher ────────────────────────────────────────────────────────────

// StartMpesaStuckWatch looks for payments that need a person and alerts PLATFORM_ALERT_EMAIL once per payment, at
// startup and then on a timer, until ctx is cancelled. With no address (or no sender) it only logs. Blocking.
func StartMpesaStuckWatch(ctx context.Context) {
	interval := MpesaStuckWatchInterval()
	log.Printf("[mpesa-stuck-watch] started (interval %s, stuck after %ds)", interval, MpesaStuckAfterSeconds())
	runStuckWatch(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println("[mpesa-stuck-watch] stopped")
			return
		case <-ticker.C:
			runStuckWatch(ctx)
		}
	}
}

func runStuckWatch(ctx context.Context) {
	conn, acquired, err := acquireAdvisoryLock(ctx, stuckWatchLockKey)
	if err != nil {
		log.Printf("[mpesa-stuck-watch] advisory lock check failed: %v", err)
		return
	}
	if !acquired {
		return
	}
	defer releaseAdvisoryLock(ctx, conn, stuckWatchLockKey)
	if _, err := AlertStuckPayments(ctx); err != nil {
		log.Printf("[mpesa-stuck-watch] %v", err)
	}
}

// GetStuckPayments lists payments pending or undelivered for longer than MPESA_STUCK_AFTER_SECONDS, phone masked.
func GetStuckPayments(ctx context.Context) (*models.StuckPaymentList, error) {
	after := MpesaStuckAfterSeconds()
	params := []db.OrderedParam{
		{Name: "p_after_seconds", Value: after},
		{Name: "p_limit", Value: 200},
	}
	var items []models.StuckPayment
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_stuck_mpesa_payments", params, &items, phoneOptions); err != nil {
		return nil, fmt.Errorf("failed to list stuck payments: %w", err)
	}
	if items == nil {
		items = []models.StuckPayment{}
	}
	for i := range items {
		items[i].PhoneNumber = MaskPhoneForDisplay(items[i].PhoneNumber)
	}
	return &models.StuckPaymentList{Items: items, AfterSeconds: after}, nil
}

// AlertStuckPayments runs one check: it records the stuck payments not alerted yet and sends them as one message.
// It returns how many NEW payments were alerted. With no address or sender configured nothing is recorded.
func AlertStuckPayments(ctx context.Context) (int, error) {
	to := strings.TrimSpace(os.Getenv(envPlatformAlertEmail))
	list, err := GetStuckPayments(ctx)
	if err != nil {
		return 0, err
	}
	if len(list.Items) == 0 {
		return 0, nil
	}
	if to == "" || stuckAlertSendFn == nil {
		log.Printf("[mpesa-stuck-watch] %d payment(s) need attention (no alert address or sender, nothing sent)", len(list.Items))
		return 0, nil
	}

	var fresh []models.StuckPayment
	for _, item := range list.Items {
		var isNew bool
		params := []db.OrderedParam{
			{Name: "p_kind", Value: item.Kind},
			{Name: "p_ref_id", Value: item.PaymentID},
		}
		if err := db.CallProcedureWithMultipleResults(ctx, "public.spo_record_stuck_alert", params, map[string]interface{}{"out_is_new": &isNew}); err != nil {
			log.Printf("[mpesa-stuck-watch] could not record the alert for %s %d: %v", item.Kind, item.PaymentID, err)
			continue
		}
		if isNew {
			fresh = append(fresh, item)
		}
	}
	if len(fresh) == 0 {
		return 0, nil
	}

	subject := fmt.Sprintf("GariPro referral: %d payment(s) need attention", len(fresh))
	if err := stuckAlertSendFn(to, subject, stuckAlertBody(fresh, list.AfterSeconds)); err != nil {
		// Take the records back so the next pass retries.
		for _, item := range fresh {
			p := []db.OrderedParam{{Name: "p_kind", Value: item.Kind}, {Name: "p_ref_id", Value: item.PaymentID}}
			if uerr := db.CallProcedure(ctx, "public.spo_unrecord_stuck_alert", p); uerr != nil {
				log.Printf("[mpesa-stuck-watch] could not take back the alert for %s %d: %v", item.Kind, item.PaymentID, uerr)
			}
		}
		return 0, fmt.Errorf("alert email failed: %w", err)
	}
	return len(fresh), nil
}

// stuckAlertBody never carries a full phone number, receipt or code: ids, kind, amount and age only.
func stuckAlertBody(items []models.StuckPayment, afterSeconds int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "These payments have been waiting longer than %d minutes and need a person:\n\n", afterSeconds/60)
	for _, it := range items {
		fmt.Fprintf(&b, "- payment #%d (%s, %s) KES %.2f, stuck %d min\n", it.PaymentID, it.Kind, it.Purpose, it.AmountKES, it.MinutesStuck)
	}
	b.WriteString("\nSettle a pending payment with POST /api/payments/mpesa/{id}/resolve.\n")
	return b.String()
}

// ─── Advisory locks ───────────────────────────────────────────────────────────

// acquireAdvisoryLock takes a session advisory lock on a dedicated connection; the release MUST run on the same
// connection. When acquired is false the connection is already closed.
func acquireAdvisoryLock(ctx context.Context, key int64) (conn *sql.Conn, acquired bool, err error) {
	sqlDB, err := db.GetDB().DB()
	if err != nil {
		return nil, false, err
	}
	conn, err = sqlDB.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&acquired); err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !acquired {
		_ = conn.Close()
		return nil, false, nil
	}
	return conn, true, nil
}

func releaseAdvisoryLock(ctx context.Context, conn *sql.Conn, key int64) {
	defer func() {
		if err := conn.Close(); err != nil {
			log.Printf("[mpesa] failed to close lock connection: %v", err)
		}
	}()
	var released bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_advisory_unlock($1)", key).Scan(&released); err != nil {
		log.Printf("[mpesa] advisory unlock failed: %v", err)
		return
	}
	if !released {
		log.Println("[mpesa] advisory unlock returned false: lock was not held by this session")
	}
}

