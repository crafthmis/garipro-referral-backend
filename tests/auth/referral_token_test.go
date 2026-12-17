package auth_test

import (
	"strings"
	"testing"
	"time"

	"referral.garipro.com/auth"
)

const refSecret = "referral-test-secret-referral-test-secret"

// The link token is made by the database; Go only checks its shape before any database call.
func TestReferralTokenShape(t *testing.T) {
	good := strings.Repeat("aB3-_", 8) + "xyz"
	if len(good) != 43 || !auth.ValidReferralTokenFormat(good) {
		t.Errorf("a 43 character base64url token was refused: %q", good)
	}
	for _, bad := range []string{"", "short", good + "x", strings.Repeat("!", 43), strings.Repeat("a", 42), strings.Repeat("a", 42) + "=", strings.Repeat("a", 42) + "+", strings.Repeat("a", 42) + "/"} {
		if auth.ValidReferralTokenFormat(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestApplyToken(t *testing.T) {
	now := time.Now()
	tok := auth.IssueApplyTokenWithSecret(refSecret, 42, now)
	id, err := auth.ParseApplyTokenWithSecret(refSecret, tok, now.Add(29*time.Minute))
	if err != nil || id != 42 {
		t.Fatalf("valid token: %d %v", id, err)
	}
	if _, err := auth.ParseApplyTokenWithSecret(refSecret, tok, now.Add(auth.ApplyTokenTTL()+time.Second)); err == nil {
		t.Error("an expired token was accepted")
	}
	if _, err := auth.ParseApplyTokenWithSecret(refSecret+"x", tok, now); err == nil {
		t.Error("a token signed with another key was accepted")
	}
	parts := strings.Split(tok, ".")
	forgedID := strings.Join([]string{parts[0], "43", parts[2], parts[3]}, ".")
	if _, err := auth.ParseApplyTokenWithSecret(refSecret, forgedID, now); err == nil {
		t.Error("a token for another referral id was accepted")
	}
	forgedExp := strings.Join([]string{parts[0], parts[1], "99999999999", parts[3]}, ".")
	if _, err := auth.ParseApplyTokenWithSecret(refSecret, forgedExp, now); err == nil {
		t.Error("a token with a stretched expiry was accepted")
	}
	for _, bad := range []string{"", "v1", "v1.1.2", "v2.1.2.abc", "v1.0.99999999999.abc", "v1.x.2.abc", strings.Repeat("a", 50)} {
		if _, err := auth.ParseApplyTokenWithSecret(refSecret, bad, now); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	t.Setenv("JWT_SECRET_KEY", refSecret)
	env, err := auth.IssueApplyToken(7, now)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := auth.ParseApplyToken(env, now); err != nil || id != 7 {
		t.Errorf("env token: %d %v", id, err)
	}
	if auth.ApplyTokenTTL() != 30*time.Minute || auth.ReferralLinkTTL != 7*24*time.Hour || auth.ReferralMaxAttempts != 5 {
		t.Error("the referral constants changed")
	}
}
