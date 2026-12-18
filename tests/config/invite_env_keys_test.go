package config_test

import (
	"encoding/json"
	"os"
	"testing"

	"referral.garipro.com/tests/testutil"
)

// The R3 keys are listed in config/env.example.json (both blocks) with the documented defaults.
func TestExampleEnvListsInviteKeys(t *testing.T) {
	raw, err := os.ReadFile(testutil.RepoPath("config", "env.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]map[string]string
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"INVITE_EXPIRY_DAYS":                      "7",
		"INVITE_DAILY_MAX":                        "30",
		"RATE_LIMIT_INVITE_VERIFY_MAX":            "20",
		"RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS": "60",
	}
	for _, block := range []string{"development", "production"} {
		for k, v := range want {
			if got := cfg[block][k]; got != v {
				t.Errorf("%s block: %s = %q, want %q", block, k, got, v)
			}
		}
	}
}
