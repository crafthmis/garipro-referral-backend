package db

import (
	"crypto/sha256"
	"encoding/hex"
)

// GenerateHash creates a SHA-256 hash from the given input string
func GenerateHash(input string) string {
	h := sha256.New()
	h.Write([]byte(input))
	return hex.EncodeToString(h.Sum(nil))
}
