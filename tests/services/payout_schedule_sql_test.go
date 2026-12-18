package services_test

import (
	"encoding/json"
	"testing"

	"referral.garipro.com/tests/testutil"
)

// The payout schedule function and procedure run on the dev database inside a rolled-back transaction. The
// batches use dates in 2040 (2040-01-02 is a Monday, 2040-01-06 a Friday) so they sit after anything the other
// tests commit.

const (
	scheduleSetSQL  = `CALL public.spo_payout_schedule_set($1::text, $2::integer, $3::integer, $4::integer, NULL)`
	scheduleReadSQL = `SELECT public.fnc_get_payout_schedule($1::text::date)::text`
)

type scheduleRow struct {
	Period      string `json:"period"`
	Weekday     int    `json:"weekday"`
	MonthDay    int    `json:"month_day"`
	NextRunDate string `json:"next_run_date"`
}

func readSchedule(t *testing.T, f *testutil.Tx, today string) scheduleRow {
	t.Helper()
	var s scheduleRow
	if err := json.Unmarshal([]byte(f.StrRow(scheduleReadSQL, today)), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func setSchedule(f *testutil.Tx, period string, weekday, monthDay any, actor int) string {
	return f.StrRow(scheduleSetSQL, period, weekday, monthDay, actor)
}

func addScheduleBatch(f *testutil.Tx, day string) {
	f.Exec(`INSERT INTO public.tbl_payout_batch (friday_date) VALUES ($1::text::date)`, day)
}

func TestPayoutScheduleDefaultsAfterSeed(t *testing.T) {
	f := testutil.NewTx(t)
	s := readSchedule(t, f, "2040-01-02")
	if s.Period != "weekly" || s.Weekday != 5 || s.MonthDay != 1 || s.NextRunDate != "2040-01-06" {
		t.Fatalf("defaults: %+v, want weekly, 5, 1, next 2040-01-06", s)
	}
	if got := readSchedule(t, f, "2040-01-06").NextRunDate; got != "2040-01-06" {
		t.Fatalf("on the Friday itself: %s, want 2040-01-06", got)
	}
	if got := readSchedule(t, f, "2040-01-07").NextRunDate; got != "2040-01-13" {
		t.Fatalf("the day after: %s, want 2040-01-13", got)
	}
	if n := f.IntRow(`SELECT count(*) FROM public.tbl_setting WHERE setting_key IN ('payout_period','payout_weekday','payout_month_day')`); n != 3 {
		t.Fatalf("%d schedule settings, want 3", n)
	}
}

func TestPayoutScheduleMissingOrInvalidValuesFallBack(t *testing.T) {
	f := testutil.NewTx(t)
	f.Exec(`DELETE FROM public.tbl_setting WHERE setting_key IN ('payout_period','payout_weekday','payout_month_day')`)
	if s := readSchedule(t, f, "2040-01-02"); s.Period != "weekly" || s.Weekday != 5 || s.MonthDay != 1 || s.NextRunDate != "2040-01-06" {
		t.Fatalf("missing rows: %+v", s)
	}
	f.Exec(`INSERT INTO public.tbl_setting (setting_key, setting_value) VALUES ('payout_period','yearly'),('payout_weekday','9'),('payout_month_day','abc')`)
	if s := readSchedule(t, f, "2040-01-02"); s.Period != "weekly" || s.Weekday != 5 || s.MonthDay != 1 || s.NextRunDate != "2040-01-06" {
		t.Fatalf("invalid rows: %+v", s)
	}
}

func TestPayoutScheduleSetValid(t *testing.T) {
	f := testutil.NewTx(t)
	admin := f.NewUser("admin", "sched-admin", true)
	if r := setSchedule(f, "fortnightly", 1, 15, admin); r != `{"ok": true}` {
		t.Fatalf("set: %s", r)
	}
	if s := readSchedule(t, f, "2040-01-02"); s.Period != "fortnightly" || s.Weekday != 1 || s.MonthDay != 15 || s.NextRunDate != "2040-01-02" {
		t.Fatalf("after set: %+v, want fortnightly, 1, 15, next 2040-01-02", s)
	}
	if d := f.StrRow(`SELECT details::text FROM public.tbl_audit_log WHERE action = 'payout_schedule_set' ORDER BY audit_id DESC LIMIT 1`); d != `{"period": "fortnightly", "weekday": "1", "month_day": "15"}` {
		t.Fatalf("audit %s", d)
	}
	if n := f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'payout_schedule_set' AND actor_id = $1`, admin); n != 1 {
		t.Fatalf("%d audit rows for the actor, want 1", n)
	}
}

func TestPayoutScheduleSetInvalid(t *testing.T) {
	f := testutil.NewTx(t)
	admin := f.NewUser("admin", "sched-admin2", true)
	cases := []struct {
		period            string
		weekday, monthDay any
		reason            string
	}{
		{"daily", 5, 1, "period_invalid"},
		{"", 5, 1, "period_invalid"},
		{"Weekly", 5, 1, "period_invalid"},
		{"weekly", 0, 1, "weekday_invalid"},
		{"weekly", 8, 1, "weekday_invalid"},
		{"weekly", 5, 0, "month_day_invalid"},
		{"monthly", 5, 29, "month_day_invalid"},
	}
	for _, c := range cases {
		want := `{"ok": false, "reason": "` + c.reason + `"}`
		if r := setSchedule(f, c.period, c.weekday, c.monthDay, admin); r != want {
			t.Errorf("%q %v %v: %s, want %s", c.period, c.weekday, c.monthDay, r, want)
		}
	}
	if s := readSchedule(t, f, "2040-01-02"); s.Period != "weekly" || s.Weekday != 5 || s.MonthDay != 1 {
		t.Fatalf("invalid calls changed the settings: %+v", s)
	}
	if n := f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'payout_schedule_set' AND actor_id = $1`, admin); n != 0 {
		t.Fatalf("%d audit rows after refused calls, want 0", n)
	}
}

func TestPayoutScheduleNullKeepsStoredValue(t *testing.T) {
	f := testutil.NewTx(t)
	admin := f.NewUser("admin", "sched-admin3", true)
	setSchedule(f, "monthly", 3, 20, admin)
	if r := setSchedule(f, "weekly", nil, nil, admin); r != `{"ok": true}` {
		t.Fatalf("set: %s", r)
	}
	if s := readSchedule(t, f, "2040-01-02"); s.Period != "weekly" || s.Weekday != 3 || s.MonthDay != 20 {
		t.Fatalf("NULL values must keep the stored ones: %+v", s)
	}
}

func TestPayoutScheduleWeeklyNextRun(t *testing.T) {
	f := testutil.NewTx(t)
	addScheduleBatch(f, "2040-01-06")
	if got := readSchedule(t, f, "2040-01-02").NextRunDate; got != "2040-01-13" {
		t.Fatalf("a Friday that already has a batch is skipped: %s, want 2040-01-13", got)
	}
	addScheduleBatch(f, "2040-01-13")
	if got := readSchedule(t, f, "2040-01-02").NextRunDate; got != "2040-01-20" {
		t.Fatalf("two batches: %s, want 2040-01-20", got)
	}
}

func TestPayoutScheduleFortnightlyNextRun(t *testing.T) {
	f := testutil.NewTx(t)
	admin := f.NewUser("admin", "sched-admin4", true)
	setSchedule(f, "fortnightly", 5, nil, admin)
	if got := readSchedule(t, f, "2040-01-02").NextRunDate; got != "2040-01-06" {
		t.Fatalf("no batch yet: %s, want 2040-01-06", got)
	}
	addScheduleBatch(f, "2040-01-06")
	if got := readSchedule(t, f, "2040-01-07").NextRunDate; got != "2040-01-20" {
		t.Fatalf("14 days after the latest batch: %s, want 2040-01-20", got)
	}
	if got := readSchedule(t, f, "2040-01-20").NextRunDate; got != "2040-01-20" {
		t.Fatalf("on the 14th day: %s, want 2040-01-20", got)
	}
}

func TestPayoutScheduleFortnightlyTwelveDays(t *testing.T) {
	f := testutil.NewTx(t)
	admin := f.NewUser("admin", "sched-admin5", true)
	setSchedule(f, "fortnightly", 5, nil, admin)
	addScheduleBatch(f, "2040-01-08") // a Sunday: the Friday of 2040-01-20 is only 12 days later
	if got := readSchedule(t, f, "2040-01-09").NextRunDate; got != "2040-01-27" {
		t.Fatalf("12 days after the latest batch: %s, want 2040-01-27", got)
	}
}

func TestPayoutScheduleMonthlyNextRun(t *testing.T) {
	f := testutil.NewTx(t)
	admin := f.NewUser("admin", "sched-admin6", true)
	setSchedule(f, "monthly", nil, 15, admin)
	if got := readSchedule(t, f, "2040-01-02").NextRunDate; got != "2040-01-15" {
		t.Fatalf("monthly 15: %s, want 2040-01-15", got)
	}
	if got := readSchedule(t, f, "2040-01-16").NextRunDate; got != "2040-02-15" {
		t.Fatalf("after the 15th: %s, want 2040-02-15", got)
	}
	addScheduleBatch(f, "2040-01-15")
	if got := readSchedule(t, f, "2040-01-02").NextRunDate; got != "2040-02-15" {
		t.Fatalf("a day that already has a batch is skipped: %s, want 2040-02-15", got)
	}
	setSchedule(f, "monthly", nil, 1, admin)
	if got := readSchedule(t, f, "2040-01-02").NextRunDate; got != "2040-02-01" {
		t.Fatalf("monthly 1: %s, want 2040-02-01", got)
	}
}
