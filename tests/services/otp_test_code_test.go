package services_test

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The sign-in service runs against the dev database through the real db layer, so it COMMITS; every user's
// first name starts with "OtpTest" and the cleanup removes the codes, audit rows and users again. Email and
// SMS are switched off in the environment, so nothing is ever sent.

func cleanupOtpTest(conn *sql.DB) {
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'OtpTest%')`
	for _, s := range []string{
		`DELETE FROM public.tbl_otp WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'OtpTest%'`,
	} {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
}

// otpTestUser adds a committed student with an encrypted email and phone and returns its email.
func otpTestUser(t *testing.T) string {
	t.Helper()
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	cleanupOtpTest(conn)
	t.Cleanup(func() { cleanupOtpTest(conn) })

	tag := time.Now().UnixNano()
	email := fmt.Sprintf("otptest-%d@example.test", tag)
	phone := fmt.Sprintf("+2547%08d", tag%100000000)
	encEmail, err := db.EncryptString(email)
	if err != nil {
		t.Fatal(err)
	}
	encPhone, err := db.EncryptString(phone)
	if err != nil {
		t.Fatal(err)
	}
	var id int
	if err := conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ('OtpTestUser', 'Student', $1, $2, 'student') RETURNING usr_id`,
		encEmail, encPhone).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return email
}

func otpContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	return ctx
}

func channelsOff(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET_KEY", "otp-test-secret-otp-test-secret-0123")
	t.Setenv("EMAIL_ENABLED", "false")
	t.Setenv("AT_API_KEY", "")
	t.Setenv("AT_USERNAME", "")
	t.Setenv("SMS_PROVIDER", "africastalking")
}

// With the test code on, sign-in works although no channel could deliver anything.
func TestSendOTPWithTestCodeSignsInAndSendsNothing(t *testing.T) {
	channelsOff(t)
	email := otpTestUser(t)
	t.Setenv("GO_ENV", "development")
	t.Setenv("OTP_TEST_CODE", "123456")
	ctx := otpContext()

	if err := services.SendOTP(ctx, models.SendOTPRequest{Identifier: email}); err != nil {
		t.Fatalf("SendOTP with the test code should not need a channel: %v", err)
	}
	user, err := services.VerifyOTP(ctx, models.VerifyOTPRequest{Identifier: email, OTP: "123456"})
	if err != nil || user == nil || user.UserID == 0 {
		t.Fatalf("the test code should sign in: %v", err)
	}
}

// The same flow without the test code needs a channel: both are off, so delivery fails. This shows the
// test above passed because of the test code and not because sending is stubbed.
func TestSendOTPWithoutTestCodeStillNeedsAChannel(t *testing.T) {
	channelsOff(t)
	email := otpTestUser(t)
	t.Setenv("GO_ENV", "development")
	t.Setenv("OTP_TEST_CODE", "")

	err := services.SendOTP(otpContext(), models.SendOTPRequest{Identifier: email})
	var ae *services.AuthError
	if !errors.As(err, &ae) || ae.Code != services.AuthCodeDeliveryFailed {
		t.Fatalf("want otp_delivery_failed, got %v", err)
	}
}

// In production the key is ignored: delivery is attempted (and fails here), and 123456 never signs in.
func TestTestCodeIgnoredInProduction(t *testing.T) {
	channelsOff(t)
	email := otpTestUser(t)
	t.Setenv("GO_ENV", "production")
	t.Setenv("OTP_TEST_CODE", "123456")
	ctx := otpContext()

	err := services.SendOTP(ctx, models.SendOTPRequest{Identifier: email})
	var ae *services.AuthError
	if !errors.As(err, &ae) || ae.Code != services.AuthCodeDeliveryFailed {
		t.Fatalf("production must still try to deliver: %v", err)
	}
	if _, err := services.VerifyOTP(ctx, models.VerifyOTPRequest{Identifier: email, OTP: "123456"}); err == nil {
		t.Fatal("123456 must not sign in when the key is ignored")
	}
}
