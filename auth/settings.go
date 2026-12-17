package auth

import (
	"time"

	"referral.garipro.com/config"
)

// Tunable one-time-code and apply-token settings. Each is read from the environment when it is used (env.json
// is loaded after package initialisation) and falls back to the default when the key is missing or invalid.
// The code length (OTPCodeLength) is not configurable: code generation, the SMS text and the format check
// all assume six digits.
const (
	envOTPTTLSeconds      = "OTP_TTL_SECONDS"
	envOTPMaxAttempts     = "OTP_MAX_ATTEMPTS"
	envOTPLockSeconds     = "OTP_LOCK_SECONDS"
	envOTPMaxSendsPerHour = "OTP_MAX_SENDS_PER_HOUR"
	envApplyTokenTTL      = "APPLY_TOKEN_TTL_SECONDS"

	defaultOTPTTLSeconds      = 300
	defaultOTPMaxAttempts     = 5
	defaultOTPLockSeconds     = 900
	defaultOTPMaxSendsPerHour = 5
	defaultApplyTokenTTL      = 1800
)

// OTPTTL is how long a one-time code stays valid (default 5 minutes).
func OTPTTL() time.Duration {
	return time.Duration(config.EnvInt(envOTPTTLSeconds, defaultOTPTTLSeconds)) * time.Second
}

// OTPMaxAttempts is the wrong tries allowed on one code before it locks (default 5).
func OTPMaxAttempts() int { return config.EnvInt(envOTPMaxAttempts, defaultOTPMaxAttempts) }

// OTPLockDuration is how long a locked code or account stays locked (default 15 minutes).
func OTPLockDuration() time.Duration {
	return time.Duration(config.EnvInt(envOTPLockSeconds, defaultOTPLockSeconds)) * time.Second
}

// OTPMaxSendsPerHour is the codes that may be sent to one account in an hour (default 5).
func OTPMaxSendsPerHour() int { return config.EnvInt(envOTPMaxSendsPerHour, defaultOTPMaxSendsPerHour) }

// ApplyTokenTTL is how long the sign-up token stays valid after the referral check (default 30 minutes).
func ApplyTokenTTL() time.Duration {
	return time.Duration(config.EnvInt(envApplyTokenTTL, defaultApplyTokenTTL)) * time.Second
}
