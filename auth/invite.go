package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
)

// Student invite codes (R3): 10 random characters from a secure source, from an alphabet without look-alike
// characters (no 0 O 1 I L). Only the SHA-256 hash of a code is stored.
const (
	inviteCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	inviteCodeLength   = 10
)

// GenerateInviteCode returns a new invite code.
func GenerateInviteCode() (string, error) {
	max := big.NewInt(int64(len(inviteCodeAlphabet)))
	var b strings.Builder
	for i := 0; i < inviteCodeLength; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("failed to generate an invite code: %w", err)
		}
		b.WriteByte(inviteCodeAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// HashInviteCode returns the SHA-256 hex digest of the code, which is what the database stores and looks up.
func HashInviteCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// ValidInviteCodeFormat reports whether code is exactly 10 characters of the invite alphabet (the caller
// trims and upper-cases first), so a wrong shape is refused before any database call.
func ValidInviteCodeFormat(code string) bool {
	if len(code) != inviteCodeLength {
		return false
	}
	for i := 0; i < len(code); i++ {
		if strings.IndexByte(inviteCodeAlphabet, code[i]) < 0 {
			return false
		}
	}
	return true
}
