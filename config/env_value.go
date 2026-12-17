package config

import (
	"os"
	"strconv"
	"strings"
)

// EnvInt reads a whole-number setting from the process environment (loaded from env.json by EnvSetup).
// A missing, non-numeric, zero or negative value gives the fallback, so a mistyped setting never turns a
// limit off. Call it when the value is used, not in a package-level variable: package variables are set
// before EnvSetup has loaded env.json and would always hold the fallback.
func EnvInt(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
