package models

// Payout and batch statuses.
const (
	PayoutStatusPending = "pending"
	PayoutStatusSending = "sending"
	PayoutStatusPaid    = "paid"
	PayoutStatusFailed  = "failed"

	BatchStatusOpen   = "open"
	BatchStatusPaused = "paused"
	BatchStatusClosed = "closed"

	// Results of spo_payout_batch_build.
	BatchBuildCreated      = "created"
	BatchBuildExists       = "exists"
	BatchBuildPausedSwitch = "paused_switch"
	BatchBuildPausedCap    = "paused_cap"
	BatchBuildNothing      = "nothing"
)

// SavePayoutDetailsRequest is the body of PUT /payout-details/mine.
type SavePayoutDetailsRequest struct {
	MpesaPhone string `json:"mpesa_phone"`
	KraPin     string `json:"kra_pin"`
}

// SavePayoutDetailsResult answers the save: whether the M-Pesa number changed.
type SavePayoutDetailsResult struct {
	NumberChanged bool `json:"number_changed"`
}

// PayoutDetailSaveRow is the database answer of spo_payout_detail_save.
type PayoutDetailSaveRow struct {
	OK                 bool    `json:"ok"`
	NumberChanged      bool    `json:"number_changed"`
	PreviousMpesaPhone *string `json:"previous_mpesa_phone"`
}

// PayoutDetail is the earner's own payout details.
type PayoutDetail struct {
	MpesaPhone      string  `json:"mpesa_phone"`
	KraPin          string  `json:"kra_pin"`
	Verified        bool    `json:"verified"`
	PayoutHoldUntil *string `json:"payout_hold_until"`
}

// StaffPayoutDetail is one row of the staff list of payout details.
type StaffPayoutDetail struct {
	UsrID           int64   `json:"usr_id"`
	FirstName       string  `json:"first_name"`
	LastName        string  `json:"last_name"`
	MpesaPhone      string  `json:"mpesa_phone"`
	KraPin          string  `json:"kra_pin"`
	Verified        bool    `json:"verified"`
	PayoutHoldUntil *string `json:"payout_hold_until"`
}

// PayoutDetailListResponse answers GET /payout-details.
type PayoutDetailListResponse struct {
	PayoutDetails []StaffPayoutDetail `json:"payout_details"`
	Count         int                 `json:"count"`
}

// PagingFilters is the limit/offset query of the staff lists (limit 0 gives the default of 50).
type PagingFilters struct {
	Limit  int `form:"limit"`
	Offset int `form:"offset"`
}

// PayoutBatch is one Friday batch.
type PayoutBatch struct {
	BatchID       int64   `json:"batch_id"`
	FridayDate    string  `json:"friday_date"`
	Status        string  `json:"status"`
	PayoutCount   int     `json:"payout_count"`
	HeldBackCount int     `json:"held_back_count"`
	TotalNet      float64 `json:"total_net"`
	TotalGross    float64 `json:"total_gross"`
	TotalWHT      float64 `json:"total_wht"`
	WHTDueDate    *string `json:"wht_due_date"`
	Note          *string `json:"note"`
}

// PayoutBatchListResponse answers GET /payouts/batches.
type PayoutBatchListResponse struct {
	Batches []PayoutBatch `json:"batches"`
	Count   int           `json:"count"`
}

// Payout is one payout of a batch.
type Payout struct {
	PayoutID       int64   `json:"payout_id"`
	UsrID          int64   `json:"usr_id"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	MpesaPhone     string  `json:"mpesa_phone"`
	Amount         float64 `json:"amount"`
	GrossAmount    float64 `json:"gross_amount"`
	WHTAmount      float64 `json:"wht_amount"`
	Status         string  `json:"status"`
	MpesaReference *string `json:"mpesa_reference"`
	FailureReason  *string `json:"failure_reason"`
	PaidAt         *string `json:"paid_at"`
}

// PayoutBatchDetail answers GET /payouts/batches/:id.
type PayoutBatchDetail struct {
	Batch   PayoutBatch `json:"batch"`
	Payouts []Payout    `json:"payouts"`
}

// WHTScheduleLine is one line of the withholding tax schedule (iTax return).
type WHTScheduleLine struct {
	UsrID       int64   `json:"usr_id"`
	KraPin      string  `json:"kra_pin"`
	GrossAmount float64 `json:"gross_amount"`
	WHTAmount   float64 `json:"wht_amount"`
	NetAmount   float64 `json:"net_amount"`
}

// WHTSchedule answers GET /payouts/batches/:id/wht-schedule.
type WHTSchedule struct {
	Schedule   []WHTScheduleLine `json:"schedule"`
	WHTDueDate *string           `json:"wht_due_date"`
}

// MarkPayoutPaidRequest is the body of POST /payouts/:id/mark-paid.
type MarkPayoutPaidRequest struct {
	Reference string `json:"reference"`
}

// MarkPayoutFailedRequest is the body of POST /payouts/:id/mark-failed.
type MarkPayoutFailedRequest struct {
	Reason string `json:"reason"`
}

// PayoutActionRow is the database answer of the payout procedures that answer {ok, reason}.
type PayoutActionRow struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// PayoutsPausedRequest is the body of PUT /payouts/pause.
type PayoutsPausedRequest struct {
	Paused *bool `json:"paused" binding:"required"`
}

// PayoutsPausedResponse answers GET and PUT /payouts/pause.
type PayoutsPausedResponse struct {
	Paused bool `json:"paused"`
}

// PayoutBatchBuildResult is the database answer of spo_payout_batch_build.
type PayoutBatchBuildResult struct {
	Status        string  `json:"status"`
	BatchID       *int64  `json:"batch_id"`
	PayoutCount   int     `json:"payout_count"`
	HeldBackCount int     `json:"held_back_count"`
	TotalNet      float64 `json:"total_net"`
	TotalGross    float64 `json:"total_gross"`
	TotalWHT      float64 `json:"total_wht"`
}

// PayoutSchedule answers GET and PUT /payouts/schedule: when the payout batch runs. Hour is the PAYOUT_BATCH_HOUR
// env key (Nairobi time); NextRunDate is YYYY-MM-DD.
type PayoutSchedule struct {
	Period      string `json:"period"`
	Weekday     int    `json:"weekday"`
	MonthDay    int    `json:"month_day"`
	Hour        int    `json:"hour"`
	NextRunDate string `json:"next_run_date"`
}

// PayoutScheduleRequest is the body of PUT /payouts/schedule. A missing weekday or month day keeps the stored value.
type PayoutScheduleRequest struct {
	Period   string `json:"period" binding:"required"`
	Weekday  *int   `json:"weekday"`
	MonthDay *int   `json:"month_day"`
}
