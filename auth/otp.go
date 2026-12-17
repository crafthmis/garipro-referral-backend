package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"time"
)

// R0 one-time-code rules (GP-SPEC-001). The values are sent to the SQL functions as parameters so
// Go is the single source of the numbers.
// The other values (lifetime, attempts, lock, sends per hour) are settings in settings.go.
const OTPCodeLength = 6

// GenerateOTP returns a uniformly random 6-digit code from crypto/rand. It is always random; the only
// fixed code is the guarded development test code (OTPTestCode in settings.go), which the caller chooses.
func GenerateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", OTPCodeLength, n.Int64()), nil
}

// HashOTP returns the hex HMAC-SHA256 of the code, bound to the user id, keyed with JWT_SECRET_KEY.
// Only this hash is stored; the code itself never is.
func HashOTP(userID uint, code string) (string, error) {
	secret := os.Getenv("JWT_SECRET_KEY")
	if secret == "" {
		return "", errors.New("JWT_SECRET_KEY is not set")
	}
	return HashOTPWithSecret(secret, userID, code), nil
}

// HashOTPWithSecret is HashOTP with an explicit key.
func HashOTPWithSecret(secret string, userID uint, code string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatUint(uint64(userID), 10)))
	m.Write([]byte{':'})
	m.Write([]byte(code))
	return hex.EncodeToString(m.Sum(nil))
}

// ValidOTPFormat reports whether s is exactly six ASCII digits.
func ValidOTPFormat(s string) bool {
	if len(s) != OTPCodeLength {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// OTPExpiresAt is when a code created at now stops being valid.
func OTPExpiresAt(now time.Time) time.Time { return now.Add(OTPTTL()) }

// IsOTPExpired reports whether a code with the given expiry can no longer be used at now.
func IsOTPExpired(expiresAt, now time.Time) bool { return !now.Before(expiresAt) }

// OTPAttemptState gives the attempts left and whether the lock applies after the given number
// of wrong tries on one code (the same rule fnc_verify_otp applies in SQL).
func OTPAttemptState(wrongTries int) (attemptsLeft int, locked bool) {
	left := OTPMaxAttempts() - wrongTries
	if left <= 0 {
		return 0, true
	}
	return left, false
}

// OTPSendAllowed reports whether another code may be sent after sendsInLastHour sends.
func OTPSendAllowed(sendsInLastHour int) bool { return sendsInLastHour < OTPMaxSendsPerHour() }
