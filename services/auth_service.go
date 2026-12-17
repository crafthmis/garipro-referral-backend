package services

import (
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Codes of an AuthError (the "error" word the controller sends).
const (
	AuthCodeInvalidIdentifier = "invalid_identifier"
	AuthCodeInvalidOTP        = "invalid_otp"
	AuthCodeExpiredOTP        = "otp_expired"
	AuthCodeLocked            = "otp_locked"
	AuthCodeRateLimited       = "otp_rate_limited"
	AuthCodeDeliveryFailed    = "otp_delivery_failed"
)

// AuthError is an authentication failure with a stable code and, for a lock or rate limit, the
// seconds to wait.
type AuthError struct {
	Code        string
	Message     string
	WaitSeconds int
}

func (e *AuthError) Error() string { return e.Message }

// UserAuthRecord is the user row returned to controllers so they can issue the JWT.
type UserAuthRecord = models.User

type otpCreateResult struct {
	OK          bool   `json:"ok"`
	Reason      string `json:"reason"`
	WaitSeconds int    `json:"wait_seconds"`
}

type otpVerifyResult struct {
	Valid        bool   `json:"valid"`
	Reason       string `json:"reason"`
	AttemptsLeft int    `json:"attempts_left"`
	WaitSeconds  int    `json:"wait_seconds"`
}

// findUser looks the user up by the normalised email or phone. It returns nil when there is none.
func findUser(ctx *gin.Context, identifier string) (*models.User, error) {
	value, isEmail, err := auth.NormalizeIdentifier(identifier)
	if err != nil {
		return nil, &AuthError{Code: AuthCodeInvalidIdentifier, Message: err.Error()}
	}
	// p_email / p_phone are encrypted by the db layer; the absent one is NULL.
	params := []db.OrderedParam{{Name: "p_email", Value: nil}, {Name: "p_phone", Value: nil}}
	if isEmail {
		params[0].Value = value
	} else {
		params[1].Value = value
	}
	var user models.User
	options := db.ResponseOption{ReturnType: db.ReturnTypeJSON}
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_user_by_identifier", params, &user, options); err != nil {
		return nil, fmt.Errorf("failed to look up user: %w", err)
	}
	if user.UserID == 0 {
		return nil, nil
	}
	return &user, nil
}

// SendOTP generates a 6-digit code, stores only its hash and sends it by email and SMS. An
// unknown or disabled account answers success without sending, so the reply does not reveal
// which identifiers are registered.
func SendOTP(ctx *gin.Context, req models.SendOTPRequest) error {
	user, err := findUser(ctx, req.Identifier)
	if err != nil {
		return err
	}
	if user == nil || !user.Enabled {
		return nil
	}

	// Development only: a configured six-digit test code replaces the random one and nothing is sent.
	testCode := auth.OTPTestCode()
	code := testCode
	if code == "" {
		var genErr error
		if code, genErr = auth.GenerateOTP(); genErr != nil {
			return fmt.Errorf("failed to generate OTP: %w", genErr)
		}
	}
	hash, err := auth.HashOTP(user.UserID, code)
	if err != nil {
		return fmt.Errorf("failed to hash OTP: %w", err)
	}

	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: user.UserID},
		{Name: "p_code_hash", Value: hash},
		{Name: "p_ttl_seconds", Value: int(auth.OTPTTL().Seconds())},
		{Name: "p_max_sends_per_hour", Value: auth.OTPMaxSendsPerHour()},
	}
	var res otpCreateResult
	options := db.ResponseOption{ReturnType: db.ReturnTypeJSON}
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_create_otp", params, &res, options); err != nil {
		return fmt.Errorf("failed to store OTP: %w", err)
	}
	if !res.OK {
		switch res.Reason {
		case "locked":
			return &AuthError{Code: AuthCodeLocked, WaitSeconds: res.WaitSeconds,
				Message: fmt.Sprintf("too many wrong codes; try again in %d minutes", (res.WaitSeconds+59)/60)}
		case "hourly_limit":
			return &AuthError{Code: AuthCodeRateLimited, WaitSeconds: res.WaitSeconds,
				Message: fmt.Sprintf("too many codes requested; try again in %d minutes", (res.WaitSeconds+59)/60)}
		default:
			return nil // user vanished between the lookup and the store
		}
	}

	if testCode != "" {
		fmt.Printf("WARN: test OTP code in use for user %d; no email or SMS sent\n", user.UserID)
		return nil
	}

	emailErr := auth.SendOTPEmail(user.Email, user.FirstName, code)
	smsErr := auth.SendOTPSMS(user.Phone, code)
	if emailErr != nil && smsErr != nil {
		// Never log the code, address or number: only that both channels failed.
		fmt.Printf("WARN: OTP delivery failed on both channels for user %d (email: %v; sms: %v)\n", user.UserID, emailErr, smsErr)
		return &AuthError{Code: AuthCodeDeliveryFailed, Message: "could not deliver the code; try again later"}
	}
	return nil
}

// VerifyOTP checks the code and returns the user. The caller (controller) issues the JWT.
func VerifyOTP(ctx *gin.Context, req models.VerifyOTPRequest) (*UserAuthRecord, error) {
	user, err := findUser(ctx, req.Identifier)
	if err != nil {
		return nil, err
	}
	invalid := &AuthError{Code: AuthCodeInvalidOTP, Message: "invalid or expired code"}
	if user == nil || !user.Enabled || !auth.ValidOTPFormat(req.OTP) {
		return nil, invalid
	}
	hash, err := auth.HashOTP(user.UserID, req.OTP)
	if err != nil {
		return nil, fmt.Errorf("failed to hash OTP: %w", err)
	}

	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: user.UserID},
		{Name: "p_code_hash", Value: hash},
		{Name: "p_max_attempts", Value: auth.OTPMaxAttempts()},
		{Name: "p_lock_seconds", Value: int(auth.OTPLockDuration().Seconds())},
	}
	var res otpVerifyResult
	options := db.ResponseOption{ReturnType: db.ReturnTypeJSON}
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_verify_otp", params, &res, options); err != nil {
		return nil, fmt.Errorf("failed to verify OTP: %w", err)
	}
	if res.Valid {
		return user, nil
	}
	switch res.Reason {
	case "locked":
		return nil, &AuthError{Code: AuthCodeLocked, WaitSeconds: res.WaitSeconds,
			Message: fmt.Sprintf("too many wrong codes; try again in %d minutes", (res.WaitSeconds+59)/60)}
	case "expired":
		return nil, &AuthError{Code: AuthCodeExpiredOTP, Message: "the code has expired; request a new one"}
	default:
		if res.AttemptsLeft > 0 {
			invalid.Message = fmt.Sprintf("invalid code; %d attempts left", res.AttemptsLeft)
		}
		return nil, invalid
	}
}

// AsAuthError returns err as an *AuthError when it is one.
func AsAuthError(err error) (*AuthError, bool) {
	var ae *AuthError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}
