package auth_test

import (
	"testing"
	"time"

	"referral.garipro.com/auth"
)

func TestOTPAndTokenSettingsDefaults(t *testing.T) {
	for _, k := range []string{"OTP_TTL_SECONDS", "OTP_MAX_ATTEMPTS", "OTP_LOCK_SECONDS", "OTP_MAX_SENDS_PER_HOUR", "APPLY_TOKEN_TTL_SECONDS"} {
		t.Setenv(k, "")
	}
	if auth.OTPTTL() != 5*time.Minute || auth.OTPMaxAttempts() != 5 || auth.OTPLockDuration() != 15*time.Minute ||
		auth.OTPMaxSendsPerHour() != 5 || auth.ApplyTokenTTL() != 30*time.Minute {
		t.Fatal("the defaults must keep the original rules: 5 minutes, 5 tries, 15 minute lock, 5 sends an hour, 30 minute apply token")
	}
}

func TestOTPAndTokenSettingsOverrides(t *testing.T) {
	t.Setenv("OTP_TTL_SECONDS", "120")
	t.Setenv("OTP_MAX_ATTEMPTS", "3")
	t.Setenv("OTP_LOCK_SECONDS", "60")
	t.Setenv("OTP_MAX_SENDS_PER_HOUR", "2")
	t.Setenv("APPLY_TOKEN_TTL_SECONDS", "600")
	if auth.OTPTTL() != 2*time.Minute || auth.OTPMaxAttempts() != 3 || auth.OTPLockDuration() != time.Minute ||
		auth.OTPMaxSendsPerHour() != 2 || auth.ApplyTokenTTL() != 10*time.Minute {
		t.Fatal("the overrides were not applied")
	}
	now := time.Now()
	if got := auth.OTPExpiresAt(now).Sub(now); got != 2*time.Minute {
		t.Fatalf("expiry follows the setting: %v", got)
	}
	if left, locked := auth.OTPAttemptState(3); left != 0 || !locked {
		t.Fatal("3 wrong tries lock when the cap is 3")
	}
	if auth.OTPSendAllowed(2) || !auth.OTPSendAllowed(1) {
		t.Fatal("the send cap follows the setting")
	}
}

func TestOTPAndTokenSettingsIgnoreBadValues(t *testing.T) {
	t.Setenv("OTP_MAX_ATTEMPTS", "0")
	t.Setenv("OTP_TTL_SECONDS", "-5")
	t.Setenv("OTP_LOCK_SECONDS", "soon")
	if auth.OTPMaxAttempts() != 5 || auth.OTPTTL() != 5*time.Minute || auth.OTPLockDuration() != 15*time.Minute {
		t.Fatal("a bad value must fall back to the default, never switch a limit off")
	}
}

func TestOTPTestCodeOnlyInDevelopmentWithSixDigits(t *testing.T) {
	cases := []struct {
		name, env, code, want string
	}{
		{"development with six digits", "development", "123456", "123456"},
		{"spaces around it are trimmed", "development", " 123456 ", "123456"},
		{"production ignores it", "production", "123456", ""},
		{"no environment ignores it", "", "123456", ""},
		{"empty means off", "development", "", ""},
		{"too short", "development", "12345", ""},
		{"too long", "development", "1234567", ""},
		{"not numeric", "development", "12345a", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("GO_ENV", c.env)
			t.Setenv(auth.OTPTestCodeKey, c.code)
			if got := auth.OTPTestCode(); got != c.want {
				t.Fatalf("OTPTestCode() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestGenerateOTPStaysRandomWithTestCode(t *testing.T) {
	t.Setenv("GO_ENV", "development")
	t.Setenv(auth.OTPTestCodeKey, "123456")
	same := 0
	for i := 0; i < 20; i++ {
		c, err := auth.GenerateOTP()
		if err != nil || !auth.ValidOTPFormat(c) {
			t.Fatalf("GenerateOTP: %q %v", c, err)
		}
		if c == "123456" {
			same++
		}
	}
	if same > 2 {
		t.Fatal("GenerateOTP must stay random; the test code is chosen by the caller")
	}
}
