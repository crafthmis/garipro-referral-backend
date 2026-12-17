package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// Referral token rules. The referral link carries a random token made by the database
// (spo_referral_create); the database stores only its SHA-256 hash and returns the plain token once. Go never
// generates or hashes it. After the referred person is verified they get a short-lived apply
// token that binds the referral id; the sign-up form must carry it.
const (
	ReferralLinkTTL      = 7 * 24 * time.Hour
	ApplyTokenTTL        = 30 * time.Minute
	ReferralMaxAttempts  = 5
	referralTokenLength  = 43 // base64url of 32 bytes, unpadded
	applyTokenVersion    = "v1"
	applyTokenSignPrefix = "referral-apply:"
)

// ErrInvalidApplyToken is returned for an apply token that is malformed, forged or expired.
var ErrInvalidApplyToken = errors.New("the apply token is not valid")

// ValidReferralTokenFormat reports whether s has the shape of a link token (43 base64url characters, so a wrong
// shape is refused before any database call).
func ValidReferralTokenFormat(s string) bool {
	if len(s) != referralTokenLength {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

func referralSecret() (string, error) {
	secret := os.Getenv("JWT_SECRET_KEY")
	if secret == "" {
		return "", errors.New("JWT_SECRET_KEY is not set")
	}
	return secret, nil
}

func applySignature(secret string, referralID uint, expires int64) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(applyTokenSignPrefix))
	m.Write([]byte(strconv.FormatUint(uint64(referralID), 10)))
	m.Write([]byte{':'})
	m.Write([]byte(strconv.FormatInt(expires, 10)))
	return hex.EncodeToString(m.Sum(nil))
}

// IssueApplyToken returns a signed token binding the referral id, valid for ApplyTokenTTL from now.
func IssueApplyToken(referralID uint, now time.Time) (string, error) {
	secret, err := referralSecret()
	if err != nil {
		return "", err
	}
	return IssueApplyTokenWithSecret(secret, referralID, now), nil
}

// IssueApplyTokenWithSecret is IssueApplyToken with an explicit key.
func IssueApplyTokenWithSecret(secret string, referralID uint, now time.Time) string {
	expires := now.Add(ApplyTokenTTL).Unix()
	return strings.Join([]string{applyTokenVersion, strconv.FormatUint(uint64(referralID), 10),
		strconv.FormatInt(expires, 10), applySignature(secret, referralID, expires)}, ".")
}

// ParseApplyToken checks the signature and the expiry and returns the referral id.
func ParseApplyToken(token string, now time.Time) (uint, error) {
	secret, err := referralSecret()
	if err != nil {
		return 0, err
	}
	return ParseApplyTokenWithSecret(secret, token, now)
}

// ParseApplyTokenWithSecret is ParseApplyToken with an explicit key.
func ParseApplyTokenWithSecret(secret, token string, now time.Time) (uint, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 4 || parts[0] != applyTokenVersion {
		return 0, ErrInvalidApplyToken
	}
	id, err := strconv.ParseUint(parts[1], 10, 32)
	if err != nil || id == 0 {
		return 0, ErrInvalidApplyToken
	}
	expires, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return 0, ErrInvalidApplyToken
	}
	if !hmac.Equal([]byte(applySignature(secret, uint(id), expires)), []byte(parts[3])) {
		return 0, ErrInvalidApplyToken
	}
	if !now.Before(time.Unix(expires, 0)) {
		return 0, ErrInvalidApplyToken
	}
	return uint(id), nil
}
