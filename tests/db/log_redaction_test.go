package db_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"referral.garipro.com/db"
)

// A failed call logs its parameters; the one-time referral link token must never reach the log.
func TestLogDatabaseErrorRedactsTheLinkToken(t *testing.T) {
	const secret = "TOKEN-VALUE-THAT-MUST-NOT-BE-LOGGED"
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	db.LogDatabaseError(context.Background(), "fnc_referral_verify", errors.New("boom"),
		map[string]interface{}{"p_token": secret, "p_id_type_code": "national_id"})
	os.Stdout = old
	w.Close()
	out, _ := io.ReadAll(r)
	if strings.Contains(string(out), secret) {
		t.Fatalf("the token was logged: %s", out)
	}
	if !strings.Contains(string(out), "[redacted]") || !strings.Contains(string(out), "national_id") {
		t.Errorf("unexpected log line: %s", out)
	}
}
