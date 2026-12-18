package services

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"referral.garipro.com/auth"
	"referral.garipro.com/config"
)

// Settings of the commission jobs, read when used.
const (
	envCommissionJobIntervalSec = "COMMISSION_JOB_INTERVAL_SECONDS"
	envPayoutBatchHour          = "PAYOUT_BATCH_HOUR"

	defaultCommissionJobIntervalSec = 3600
	defaultPayoutBatchHour          = 6
)

// Advisory lock keys of the commission jobs (see mpesa_jobs.go for the pattern).
const (
	commissionSweepLockKey int64 = 7310000003
	payoutBatchLockKey     int64 = 7310000004
)

// payoutAlertSendFn sends the finance email of the payout job. It defaults to the shared SMTP sender.
var payoutAlertSendFn = auth.SendEmail

// SetPayoutAlertSender replaces the finance email sender (tests must never send real email). Returns a
// restore func.
func SetPayoutAlertSender(fn func(to, subject, body string) error) (restore func()) {
	old := payoutAlertSendFn
	payoutAlertSendFn = fn
	return func() { payoutAlertSendFn = old }
}

// sendPayoutAlert emails finance (PLATFORM_ALERT_EMAIL). With no address nothing is sent; a failure is only
// logged.
func sendPayoutAlert(subject, body string) {
	to := strings.TrimSpace(os.Getenv(envPlatformAlertEmail))
	if to == "" || payoutAlertSendFn == nil {
		return
	}
	if err := payoutAlertSendFn(to, subject, body); err != nil {
		log.Printf("[payout-batch] finance email not sent: %v", err)
	}
}

func commissionJobInterval() time.Duration {
	return time.Duration(config.EnvInt(envCommissionJobIntervalSec, defaultCommissionJobIntervalSec)) * time.Second
}

// StartCommissionSweep releases held commissions whose hold has passed, at startup and then every
// COMMISSION_JOB_INTERVAL_SECONDS, until ctx is cancelled. Blocking: launch it in its own goroutine.
func StartCommissionSweep(ctx context.Context) {
	interval := commissionJobInterval()
	log.Printf("[commission-sweep] started (interval %s)", interval)
	runCommissionSweepJob(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println("[commission-sweep] stopped")
			return
		case <-ticker.C:
			runCommissionSweepJob(ctx)
		}
	}
}

func runCommissionSweepJob(ctx context.Context) {
	conn, acquired, err := acquireAdvisoryLock(ctx, commissionSweepLockKey)
	if err != nil {
		log.Printf("[commission-sweep] advisory lock check failed: %v", err)
		return
	}
	if !acquired {
		return
	}
	defer releaseAdvisoryLock(ctx, conn, commissionSweepLockKey)
	released, err := RunCommissionSweep(ctx)
	if err != nil {
		log.Printf("[commission-sweep] %v", err)
		return
	}
	if released > 0 {
		log.Printf("[commission-sweep] released %d commission(s)", released)
	}
}

// nairobiLocation is Africa/Nairobi, or a fixed UTC+3 zone when the time zone database is missing.
func nairobiLocation() *time.Location {
	if loc, err := time.LoadLocation("Africa/Nairobi"); err == nil {
		return loc
	}
	return time.FixedZone("EAT", 3*60*60)
}

// PayoutRunDue reports whether the payout batch is due at now: nextRun (the next_run_date of the schedule,
// YYYY-MM-DD) is today in Nairobi and the hour is at or after PAYOUT_BATCH_HOUR. It returns today's date.
func PayoutRunDue(now time.Time, nextRun string) (time.Time, bool) {
	local := now.In(nairobiLocation())
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if nextRun != today.Format("2006-01-02") || local.Hour() < config.EnvInt(envPayoutBatchHour, defaultPayoutBatchHour) {
		return time.Time{}, false
	}
	return today, true
}

// StartPayoutBatch builds the payout batch, at startup and then every COMMISSION_JOB_INTERVAL_SECONDS, until
// ctx is cancelled. The schedule (period, weekday, month day) is read from the database on every wake-up; it
// builds only when the next run date is today in Nairobi and the hour is at or after PAYOUT_BATCH_HOUR. The
// procedure is idempotent per run date, so the later wake-ups change nothing. Blocking: launch it in its own
// goroutine.
func StartPayoutBatch(ctx context.Context) {
	interval := commissionJobInterval()
	log.Printf("[payout-batch] started (interval %s, from hour %d on the scheduled day, Nairobi time)", interval,
		config.EnvInt(envPayoutBatchHour, defaultPayoutBatchHour))
	runPayoutBatchJob(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println("[payout-batch] stopped")
			return
		case <-ticker.C:
			runPayoutBatchJob(ctx)
		}
	}
}

func runPayoutBatchJob(ctx context.Context) {
	now := time.Now()
	schedule, err := readPayoutSchedule(ctx)
	if err != nil {
		log.Printf("[payout-batch] schedule not read: %v", err)
		return
	}
	runDate, due := PayoutRunDue(now, schedule.NextRunDate)
	if !due {
		return
	}
	conn, acquired, err := acquireAdvisoryLock(ctx, payoutBatchLockKey)
	if err != nil {
		log.Printf("[payout-batch] advisory lock check failed: %v", err)
		return
	}
	if !acquired {
		return
	}
	defer releaseAdvisoryLock(ctx, conn, payoutBatchLockKey)
	out, err := BuildPayoutBatch(ctx, runDate)
	if err != nil {
		log.Printf("[payout-batch] %v", err)
		return
	}
	if out.Status != "exists" {
		log.Printf("[payout-batch] %s: %s (%d payout(s), %d held back)", runDate.Format("2006-01-02"), out.Status, out.PayoutCount, out.HeldBackCount)
	}
}
