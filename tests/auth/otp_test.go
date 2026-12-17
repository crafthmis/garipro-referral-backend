package auth_test

import (
	"strings"
	"testing"
	"time"

	"referral.garipro.com/auth"
)

func TestGenerateOTP(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		c, err := auth.GenerateOTP()
		if err != nil || !auth.ValidOTPFormat(c) {
			t.Fatalf("bad code %q err %v", c, err)
		}
		seen[c] = true
	}
	if len(seen) < 150 {
		t.Fatalf("codes not random enough: %d distinct of 200", len(seen))
	}
}

func TestHashOTP(t *testing.T) {
	h1 := auth.HashOTPWithSecret("s", 1, "123456")
	if h1 == auth.HashOTPWithSecret("s", 1, "123457") || h1 == auth.HashOTPWithSecret("s", 2, "123456") || h1 == auth.HashOTPWithSecret("t", 1, "123456") {
		t.Fatal("hash must depend on code, user and secret")
	}
	if h1 != auth.HashOTPWithSecret("s", 1, "123456") || strings.Contains(h1, "123456") {
		t.Fatal("hash must be stable and not contain the code")
	}
	t.Setenv("JWT_SECRET_KEY", "")
	if _, err := auth.HashOTP(1, "123456"); err == nil {
		t.Fatal("expected error without secret")
	}
}

func TestOTPRules(t *testing.T) {
	now := time.Now()
	exp := auth.OTPExpiresAt(now)
	if exp.Sub(now) != 5*time.Minute || auth.IsOTPExpired(exp, now.Add(4*time.Minute+59*time.Second)) || !auth.IsOTPExpired(exp, exp) {
		t.Fatal("expiry rule is 5 minutes")
	}
	if left, locked := auth.OTPAttemptState(4); left != 1 || locked {
		t.Fatal("4 wrong tries: 1 left")
	}
	if left, locked := auth.OTPAttemptState(5); left != 0 || !locked {
		t.Fatal("5 wrong tries lock")
	}
	if auth.OTPLockDuration() != 15*time.Minute || !auth.OTPSendAllowed(4) || auth.OTPSendAllowed(5) {
		t.Fatal("lock 15 minutes, 5 sends per hour")
	}
	for _, bad := range []string{"", "12345", "1234567", "12a456", "１２３４５６"} {
		if auth.ValidOTPFormat(bad) {
			t.Fatalf("%q should be invalid", bad)
		}
	}
}

func TestNormalizeIdentifier(t *testing.T) {
	cases := map[string]struct {
		want  string
		email bool
	}{
		"  Jo@Example.COM ": {"jo@example.com", true},
		"0712 345 678":      {"+254712345678", false},
		"0112345678":        {"+254112345678", false},
		"712345678":         {"+254712345678", false},
		"254712345678":      {"+254712345678", false},
		"+254712345678":     {"+254712345678", false},
	}
	for in, c := range cases {
		got, isEmail, err := auth.NormalizeIdentifier(in)
		if err != nil || got != c.want || isEmail != c.email {
			t.Errorf("%q -> %q %v %v", in, got, isEmail, err)
		}
	}
	for _, bad := range []string{"", "abc", "a@", "12345", "07123abc"} {
		if _, _, err := auth.NormalizeIdentifier(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}
