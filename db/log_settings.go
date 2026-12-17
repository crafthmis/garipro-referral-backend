package db

import (
	"fmt"
	"strconv"
	"strings"
)

// LogSettingsWarning returns a warning line when the PostgreSQL server logs statements or slow
// queries (log_statement is not "none", or log_min_duration_statement is 0 or more). Voucher
// secrets travel as bound parameters and would end up in such logs, so operators must know. The
// line names the settings and their values only, never a parameter, key or code. It returns ""
// when the settings are safe or cannot be read.
func LogSettingsWarning() string {
	if DB == nil {
		return ""
	}
	var logStatement, minDuration string
	if err := DB.Raw("SHOW log_statement").Scan(&logStatement).Error; err != nil {
		return ""
	}
	if err := DB.Raw("SHOW log_min_duration_statement").Scan(&minDuration).Error; err != nil {
		return ""
	}
	return LogSettingsWarningFor(logStatement, minDuration)
}

// LogSettingsWarningFor builds the warning from the two setting values.
func LogSettingsWarningFor(logStatement, minDuration string) string {
	logStatement = strings.TrimSpace(strings.ToLower(logStatement))
	minDuration = strings.TrimSpace(strings.ToLower(minDuration))
	var reasons []string
	if logStatement != "" && logStatement != "none" {
		reasons = append(reasons, fmt.Sprintf("log_statement=%s", logStatement))
	}
	if durationLogsStatements(minDuration) {
		reasons = append(reasons, fmt.Sprintf("log_min_duration_statement=%s", minDuration))
	}
	if len(reasons) == 0 {
		return ""
	}
	return "WARN: PostgreSQL statement logging is on (" + strings.Join(reasons, ", ") +
		"); bound parameters, including voucher secrets, may be written to the server log. " +
		"Set log_statement=none and log_min_duration_statement=-1."
}

// durationLogsStatements reports whether a log_min_duration_statement value ("-1", "0", "250ms",
// "1s") means statements are logged (0 or more).
func durationLogsStatements(v string) bool {
	if v == "" || strings.HasPrefix(v, "-") {
		return false
	}
	end := 0
	for end < len(v) && v[end] >= '0' && v[end] <= '9' {
		end++
	}
	if end == 0 {
		return false
	}
	_, err := strconv.Atoi(v[:end])
	return err == nil
}
