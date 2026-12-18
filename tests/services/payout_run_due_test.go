package services_test

import (
	"testing"
	"time"

	"referral.garipro.com/services"
)

// The job builds a batch only when the next run date is today in Nairobi and the hour is reached.
func TestPayoutRunDue(t *testing.T) {
	t.Setenv("PAYOUT_BATCH_HOUR", "")
	nairobi := time.FixedZone("EAT", 3*60*60)
	at := func(day string, hour int) time.Time {
		d, _ := time.Parse("2006-01-02", day)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, nairobi)
	}
	cases := []struct {
		name    string
		now     time.Time
		nextRun string
		due     bool
	}{
		{"default Friday at 06:00", at("2040-01-06", 6), "2040-01-06", true},
		{"default Friday at 23:00", at("2040-01-06", 23), "2040-01-06", true},
		{"default Friday before the hour", at("2040-01-06", 5), "2040-01-06", false},
		{"Saturday, the Friday was missed", at("2040-01-07", 9), "2040-01-13", false},
		{"Thursday before the Friday", at("2040-01-05", 9), "2040-01-06", false},
		{"no next run date", at("2040-01-06", 9), "", false},
		{"UTC time that is already Friday in Nairobi", time.Date(2040, 1, 5, 21, 30, 0, 0, time.UTC), "2040-01-06", false},
		{"UTC 03:30 is 06:30 in Nairobi", time.Date(2040, 1, 6, 3, 30, 0, 0, time.UTC), "2040-01-06", true},
	}
	for _, c := range cases {
		day, due := services.PayoutRunDue(c.now, c.nextRun)
		if due != c.due {
			t.Errorf("%s: due=%v, want %v", c.name, due, c.due)
		}
		if due && day.Format("2006-01-02") != c.nextRun {
			t.Errorf("%s: run date %s, want %s", c.name, day.Format("2006-01-02"), c.nextRun)
		}
	}
	t.Setenv("PAYOUT_BATCH_HOUR", "9")
	if _, due := services.PayoutRunDue(at("2040-01-06", 8), "2040-01-06"); due {
		t.Error("hour 9: due at 08:00")
	}
	if _, due := services.PayoutRunDue(at("2040-01-06", 9), "2040-01-06"); !due {
		t.Error("hour 9: not due at 09:00")
	}
}
