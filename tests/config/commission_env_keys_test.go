package config_test

import (
	"encoding/json"
	"os"
	"testing"

	"referral.garipro.com/tests/testutil"
)

// The R4 keys are listed in config/env.example.json (both blocks) with the documented defaults.
func TestExampleEnvListsCommissionKeys(t *testing.T) {
	raw, err := os.ReadFile(testutil.RepoPath("config", "env.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]map[string]string
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PAYOUT_MIN_KES":                  "1000",
		"PAYOUT_WEEKLY_CAP_KES":           "500000",
		"PAYOUT_SPIKE_SALES_PER_DAY":      "20",
		"PAYOUT_NUMBER_CHANGE_HOLD_HOURS": "72",
		"PAYOUT_BATCH_HOUR":               "6",
		"COMMISSION_JOB_INTERVAL_SECONDS": "3600",
	}
	for _, block := range []string{"development", "production"} {
		for k, v := range want {
			if got := cfg[block][k]; got != v {
				t.Errorf("%s block: %s = %q, want %q", block, k, got, v)
			}
		}
	}
}
