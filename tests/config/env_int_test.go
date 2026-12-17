package config_test

import (
	"testing"

	"referral.garipro.com/config"
)

func TestEnvIntFallsBackOnMissingOrBadValues(t *testing.T) {
	const key = "TEST_ENV_INT_SETTING"
	for _, c := range []struct {
		name, value string
		want        int
	}{
		{"valid", "45", 45},
		{"padded", " 45 ", 45},
		{"empty", "", 7},
		{"text", "ten", 7},
		{"decimal", "1.5", 7},
		{"zero", "0", 7},
		{"negative", "-3", 7},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(key, c.value)
			if got := config.EnvInt(key, 7); got != c.want {
				t.Fatalf("EnvInt(%q) = %d, want %d", c.value, got, c.want)
			}
		})
	}
}
