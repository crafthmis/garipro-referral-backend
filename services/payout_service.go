package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/config"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Settings read when used (defaults here, entries in config/env.example.json).
const (
	envPayoutMinKES          = "PAYOUT_MIN_KES"
	envPayoutWeeklyCapKES    = "PAYOUT_WEEKLY_CAP_KES"
	envPayoutSpikeSalesDay   = "PAYOUT_SPIKE_SALES_PER_DAY"
	envPayoutNumberHoldHours = "PAYOUT_NUMBER_CHANGE_HOLD_HOURS"

	defaultPayoutMinKES          = 1000
	defaultPayoutWeeklyCapKES    = 500000
	defaultPayoutSpikeSalesDay   = 20
	defaultPayoutNumberHoldHours = 72

	// settingPayoutsPaused is the key of the switch that stops the payout batch.
	settingPayoutsPaused = "payouts_paused"

	payoutReferenceMin = 3
	payoutReferenceMax = 50
	payoutReasonMax    = 200
)

var (
	// A Kenyan mobile number in the stored +E.164 form: +2547xxxxxxxx or +2541xxxxxxxx.
	kenyanMobileRE = regexp.MustCompile(`^\+254[17][0-9]{8}$`)
	// A KRA PIN: A, nine digits and a letter.
	kraPinRE = regexp.MustCompile(`^A[0-9]{9}[A-Z]$`)
)

// decryptStored returns the plain text of a value the database layer left encrypted (the OUT parameter of a
// procedure and a scalar answer are not decrypted by the db layer). A value that does not decrypt is
// returned empty.
func decryptStored(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	plain, err := db.DecryptString(v)
	if err != nil {
		return ""
	}
	return plain
}

// GetMyPayoutDetails returns the signed-in earner's payout details; nil when none were saved yet.
func GetMyPayoutDetails(ctx *gin.Context, userID uint) (*models.PayoutDetail, error) {
	var out models.PayoutDetail
	params := []db.OrderedParam{{Name: "p_usr_id", Value: int64(userID)}}
	found, err := scalarJSON(ctx, "fnc_get_payout_detail", params, &out)
	if err != nil {
		return nil, fmt.Errorf("failed to get your payout details: %w", err)
	}
	if !found {
		return nil, nil
	}
	out.MpesaPhone = decryptStored(out.MpesaPhone)
	out.KraPin = decryptStored(out.KraPin)
	return &out, nil
}

// SavePayoutDetails saves the earner's M-Pesa number and KRA PIN. Changing the number clears the verification
// and holds payouts; the old number and the account email are told by the notice sender (best effort).
func SavePayoutDetails(ctx *gin.Context, userID uint, req models.SavePayoutDetailsRequest) (*models.SavePayoutDetailsResult, error) {
	var l fieldList
	phone, perr := auth.NormalizePhone(req.MpesaPhone)
	if perr != nil || !kenyanMobileRE.MatchString(phone) {
		l.add("mpesa_phone", "Enter a Kenyan mobile number, for example 0712345678")
		phone = ""
	}
	pin := strings.ToUpper(strings.TrimSpace(req.KraPin))
	if !kraPinRE.MatchString(pin) {
		l.add("kra_pin", "Enter a KRA PIN: A, nine digits and a letter, for example A123456789B")
		pin = ""
	}
	if err := l.err(); err != nil {
		return nil, err
	}

	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: int64(userID)},
		{Name: "p_mpesa_phone", Value: phone},
		{Name: "p_kra_pin", Value: pin},
		{Name: "p_hold_hours", Value: config.EnvInt(envPayoutNumberHoldHours, defaultPayoutNumberHoldHours)},
	}
	var row models.PayoutDetailSaveRow
	if err := callJSONResultProcedure(ctx, "spo_payout_detail_save", params, &row); err != nil {
		return nil, fmt.Errorf("failed to save your payout details: %w", MapCommissionDBError(err))
	}
	if !row.OK {
		return nil, fmt.Errorf("failed to save your payout details: the database refused them")
	}

	if row.NumberChanged && row.PreviousMpesaPhone != nil {
		if previous := decryptStored(*row.PreviousMpesaPhone); previous != "" {
			noticePayoutNumberChanged(ctx, userID, previous)
		}
	}
	return &models.SavePayoutDetailsResult{NumberChanged: row.NumberChanged}, nil
}

// noticePayoutNumberChanged tells the old number (SMS) and the account email that the payout number changed.
// The text carries no number and no PIN. Best effort: nothing is returned.
func noticePayoutNumberChanged(ctx *gin.Context, userID uint, previousPhone string) {
	const subject = "Your GariPro payout number was changed"
	text := "GariPro: your payout number was changed. If this was not you, contact " + SupportContact + " now."
	contacts := []Contact{{Phone: previousPhone}}
	if ins, err := GetMyInstructor(ctx, userID); err != nil {
		log.Printf("[payout] account email not found for user %d: %v", userID, err)
	} else if ins != nil && strings.TrimSpace(ins.Email) != "" {
		contacts = append(contacts, Contact{Email: ins.Email})
	}
	sendNotice(contacts, subject, text)
}

// ListPayoutDetails lists the payout details of every earner (staff).
func ListPayoutDetails(ctx *gin.Context, filters models.PagingFilters) (*models.PayoutDetailListResponse, error) {
	params := []db.OrderedParam{
		{Name: "p_limit", Value: pageLimit(filters.Limit)},
		{Name: "p_offset", Value: pageOffset(filters.Offset)},
	}
	var out models.PayoutDetailListResponse
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_payout_details", params, &out, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list payout details: %w", err)
	}
	if out.PayoutDetails == nil {
		out.PayoutDetails = []models.StaffPayoutDetail{}
	}
	return &out, nil
}

// VerifyPayoutDetails marks an earner's payout details verified (staff).
func VerifyPayoutDetails(ctx *gin.Context, userID, actorID uint) error {
	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: int64(userID)},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	var row models.PayoutActionRow
	if err := callJSONResultProcedure(ctx, "spo_payout_detail_verify", params, &row); err != nil {
		return fmt.Errorf("failed to verify the payout details: %w", MapCommissionDBError(err))
	}
	if row.OK {
		return nil
	}
	switch row.Reason {
	case "not_found":
		return payoutDetailsNotFound()
	case "kra_pin_required":
		return kraPinRequired()
	case "mpesa_phone_required":
		return mpesaPhoneRequired()
	}
	return fmt.Errorf("failed to verify the payout details: unexpected answer %q", row.Reason)
}

// ListPayoutBatches lists the Friday batches, newest first (staff).
func ListPayoutBatches(ctx *gin.Context, filters models.PagingFilters) (*models.PayoutBatchListResponse, error) {
	params := []db.OrderedParam{
		{Name: "p_limit", Value: pageLimit(filters.Limit)},
		{Name: "p_offset", Value: pageOffset(filters.Offset)},
	}
	var out models.PayoutBatchListResponse
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_payout_batches", params, &out, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list payout batches: %w", err)
	}
	if out.Batches == nil {
		out.Batches = []models.PayoutBatch{}
	}
	return &out, nil
}

// GetPayoutBatch returns one batch with its payouts (staff). A missing batch is 404 batch_not_found.
func GetPayoutBatch(ctx *gin.Context, batchID int64) (*models.PayoutBatchDetail, error) {
	var out models.PayoutBatchDetail
	params := []db.OrderedParam{{Name: "p_batch_id", Value: batchID}}
	found, err := scalarJSON(ctx, "fnc_get_payout_batch", params, &out)
	if err != nil {
		return nil, fmt.Errorf("failed to get the payout batch: %w", err)
	}
	if !found || out.Batch.BatchID == 0 {
		return nil, batchNotFound()
	}
	if out.Payouts == nil {
		out.Payouts = []models.Payout{}
	}
	for i := range out.Payouts {
		out.Payouts[i].MpesaPhone = decryptStored(out.Payouts[i].MpesaPhone)
	}
	return &out, nil
}

// GetPayoutWHTSchedule returns the withholding tax schedule of a batch for the iTax return (staff).
func GetPayoutWHTSchedule(ctx *gin.Context, batchID int64) (*models.WHTSchedule, error) {
	var out models.WHTSchedule
	params := []db.OrderedParam{{Name: "p_batch_id", Value: batchID}}
	found, err := scalarJSON(ctx, "fnc_get_payout_wht_schedule", params, &out)
	if err != nil {
		return nil, fmt.Errorf("failed to get the withholding tax schedule: %w", err)
	}
	if !found {
		return nil, batchNotFound()
	}
	if out.Schedule == nil {
		out.Schedule = []models.WHTScheduleLine{}
	}
	for i := range out.Schedule {
		out.Schedule[i].KraPin = decryptStored(out.Schedule[i].KraPin)
	}
	return &out, nil
}

// MarkPayoutPaid records that a pending payout was paid by hand, with the M-Pesa reference (staff).
func MarkPayoutPaid(ctx *gin.Context, payoutID int64, actorID uint, req models.MarkPayoutPaidRequest) error {
	ref := strings.TrimSpace(req.Reference)
	if n := utf8.RuneCountInString(ref); n < payoutReferenceMin || n > payoutReferenceMax {
		return singleFieldError("reference", "The reference must be 3 to 50 characters")
	}
	params := []db.OrderedParam{
		{Name: "p_payout_id", Value: payoutID},
		{Name: "p_reference", Value: ref},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	return payoutAction(ctx, "spo_payout_mark_paid", params, "mark the payout paid")
}

// MarkPayoutFailed records that a pending payout failed; its commission rows return to payable (staff).
func MarkPayoutFailed(ctx *gin.Context, payoutID int64, actorID uint, req models.MarkPayoutFailedRequest) error {
	reason := strings.TrimSpace(req.Reason)
	switch {
	case reason == "":
		return singleFieldError("reason", "Give a reason")
	case utf8.RuneCountInString(reason) > payoutReasonMax:
		return singleFieldError("reason", "The reason is too long (200 characters at most)")
	}
	params := []db.OrderedParam{
		{Name: "p_payout_id", Value: payoutID},
		{Name: "p_reason", Value: reason},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	return payoutAction(ctx, "spo_payout_mark_failed", params, "mark the payout failed")
}

func payoutAction(ctx *gin.Context, procedure string, params []db.OrderedParam, what string) error {
	var row models.PayoutActionRow
	if err := callJSONResultProcedure(ctx, procedure, params, &row); err != nil {
		return fmt.Errorf("failed to %s: %w", what, MapCommissionDBError(err))
	}
	if row.OK {
		return nil
	}
	switch row.Reason {
	case "not_found":
		return payoutNotFound()
	case "not_pending":
		return payoutNotPending()
	case "reference_taken":
		return referenceTaken()
	}
	return fmt.Errorf("failed to %s: unexpected answer %q", what, row.Reason)
}

// GetPayoutsPaused reports whether the payout batch is switched off.
func GetPayoutsPaused(ctx context.Context) (bool, error) {
	var raw sql.NullString
	params := []db.OrderedParam{{Name: "p_key", Value: settingPayoutsPaused}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_setting", params, &raw, db.ResponseOption{ReturnType: db.ReturnTypeScalar}); err != nil {
		return false, fmt.Errorf("failed to read the payout switch: %w", err)
	}
	return raw.Valid && strings.EqualFold(strings.TrimSpace(raw.String), "true"), nil
}

// SetPayoutsPaused switches the payout batch off (true) or on (false) and returns the new state (staff).
func SetPayoutsPaused(ctx *gin.Context, actorID uint, paused bool) (bool, error) {
	value := "false"
	if paused {
		value = "true"
	}
	params := []db.OrderedParam{
		{Name: "p_key", Value: settingPayoutsPaused},
		{Name: "p_value", Value: value},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	if err := db.CallProcedure(ctx, "spo_setting_set", params); err != nil {
		return false, fmt.Errorf("failed to set the payout switch: %w", err)
	}
	return paused, nil
}

// BuildPayoutBatch builds the batch of one Friday (fridayDate is that day, as a date). The procedure is
// idempotent per date: a second call answers "exists" and changes nothing. The limits come from the settings
// (read now); finance is emailed a summary of a new batch and an alert when the weekly cap paused it. The
// mails carry counts and totals only, never numbers or PINs.
func BuildPayoutBatch(ctx context.Context, fridayDate time.Time) (*models.PayoutBatchBuildResult, error) {
	params := []db.OrderedParam{
		{Name: "p_friday_date", Value: fridayDate.Format("2006-01-02")},
		{Name: "p_min_amount", Value: config.EnvInt(envPayoutMinKES, defaultPayoutMinKES)},
		{Name: "p_cap_amount", Value: config.EnvInt(envPayoutWeeklyCapKES, defaultPayoutWeeklyCapKES)},
		{Name: "p_spike_sales", Value: config.EnvInt(envPayoutSpikeSalesDay, defaultPayoutSpikeSalesDay)},
	}
	var out models.PayoutBatchBuildResult
	if err := callJSONResultProcedure(ctx, "spo_payout_batch_build", params, &out); err != nil {
		return nil, fmt.Errorf("failed to build the payout batch: %w", err)
	}

	date := fridayDate.Format("2006-01-02")
	switch out.Status {
	case models.BatchBuildCreated:
		sendPayoutAlert(fmt.Sprintf("GariPro referral: payout batch of %s", date),
			fmt.Sprintf("The payout batch of %s was built.\n\nPayouts: %d\nEarners held back: %d\nTotal net: KES %.2f\nTotal gross: KES %.2f\nWithholding tax: KES %.2f\n\nSend each payout and mark it paid in the admin area.\n",
				date, out.PayoutCount, out.HeldBackCount, out.TotalNet, out.TotalGross, out.TotalWHT))
	case models.BatchBuildPausedCap:
		sendPayoutAlert(fmt.Sprintf("GariPro referral: payout batch of %s is paused", date),
			fmt.Sprintf("ALERT: the payout batch of %s is above the weekly cap (KES %d) and was paused. Nothing was batched.\n\nEarners who would be paid: %d\nEarners held back: %d\nTotal net: KES %.2f\nTotal gross: KES %.2f\nWithholding tax: KES %.2f\n\nCheck the commissions before the next run.\n",
				date, config.EnvInt(envPayoutWeeklyCapKES, defaultPayoutWeeklyCapKES), out.PayoutCount, out.HeldBackCount, out.TotalNet, out.TotalGross, out.TotalWHT))
	case models.BatchBuildPausedSwitch:
		log.Printf("[payout-batch] %s: payouts are switched off, nothing built", date)
	}
	return &out, nil
}

// payoutScheduleRow is the database answer of fnc_get_payout_schedule.
type payoutScheduleRow struct {
	Period      string `json:"period"`
	Weekday     int    `json:"weekday"`
	MonthDay    int    `json:"month_day"`
	NextRunDate string `json:"next_run_date"`
}

// readPayoutSchedule reads the schedule and the next run date counted from today in Nairobi.
func readPayoutSchedule(ctx context.Context) (*models.PayoutSchedule, error) {
	today := time.Now().In(nairobiLocation()).Format("2006-01-02")
	var raw sql.NullString
	params := []db.OrderedParam{{Name: "p_today", Value: today}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_payout_schedule", params, &raw, db.ResponseOption{ReturnType: db.ReturnTypeScalar}); err != nil {
		return nil, err
	}
	var row payoutScheduleRow
	if !raw.Valid || json.Unmarshal([]byte(raw.String), &row) != nil {
		return nil, fmt.Errorf("fnc_get_payout_schedule returned no readable answer")
	}
	return &models.PayoutSchedule{
		Period:      row.Period,
		Weekday:     row.Weekday,
		MonthDay:    row.MonthDay,
		Hour:        config.EnvInt(envPayoutBatchHour, defaultPayoutBatchHour),
		NextRunDate: row.NextRunDate,
	}, nil
}

// GetPayoutSchedule returns the payout schedule with the next run date (staff).
func GetPayoutSchedule(ctx *gin.Context) (*models.PayoutSchedule, error) {
	out, err := readPayoutSchedule(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read the payout schedule: %w", err)
	}
	return out, nil
}

// SetPayoutSchedule saves the payout schedule and returns the new one (staff). The database checks the values.
func SetPayoutSchedule(ctx *gin.Context, actorID uint, req models.PayoutScheduleRequest) (*models.PayoutSchedule, error) {
	params := []db.OrderedParam{
		{Name: "p_period", Value: strings.TrimSpace(req.Period)},
		{Name: "p_weekday", Value: nullableInt(req.Weekday)},
		{Name: "p_month_day", Value: nullableInt(req.MonthDay)},
		{Name: "p_actor_id", Value: int64(actorID)},
	}
	var row models.PayoutActionRow
	if err := callJSONResultProcedure(ctx, "spo_payout_schedule_set", params, &row); err != nil {
		return nil, fmt.Errorf("failed to save the payout schedule: %w", MapCommissionDBError(err))
	}
	if !row.OK {
		switch row.Reason {
		case "period_invalid":
			return nil, payoutScheduleInvalid("period_invalid", "The period must be weekly, fortnightly or monthly")
		case "weekday_invalid":
			return nil, payoutScheduleInvalid("weekday_invalid", "The weekday must be 1 (Monday) to 7 (Sunday)")
		case "month_day_invalid":
			return nil, payoutScheduleInvalid("month_day_invalid", "The day of the month must be 1 to 28")
		}
		return nil, fmt.Errorf("failed to save the payout schedule: unexpected answer %q", row.Reason)
	}
	return GetPayoutSchedule(ctx)
}

// nullableInt is nil (SQL NULL, keep the stored value) or the number.
func nullableInt(v *int) interface{} {
	if v == nil {
		return nil
	}
	return *v
}
