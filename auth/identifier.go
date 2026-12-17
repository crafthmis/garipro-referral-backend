package auth

import (
	"errors"
	"net/mail"
	"strings"
)

// ErrInvalidIdentifier is returned when a login identifier is neither an email nor a phone number.
var ErrInvalidIdentifier = errors.New("enter a valid email address or phone number")

// NormalizeIdentifier turns what a user typed into the stored form: an email is trimmed and lower
// cased; a phone number becomes +E.164 (Kenyan 07.., 01.., 7.., 254.. and +254.. are accepted).
// isEmail tells which kind it was.
func NormalizeIdentifier(raw string) (value string, isEmail bool, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false, ErrInvalidIdentifier
	}
	if strings.Contains(s, "@") {
		addr, perr := mail.ParseAddress(s)
		if perr != nil || addr.Address != s || len(s) > 254 {
			return "", true, ErrInvalidIdentifier
		}
		return strings.ToLower(s), true, nil
	}
	phone, perr := NormalizePhone(s)
	if perr != nil {
		return "", false, perr
	}
	return phone, false, nil
}

// NormalizePhone returns the +E.164 form of a phone number.
func NormalizePhone(raw string) (string, error) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return "", ErrInvalidIdentifier
		}
	}
	s := b.String()
	switch {
	case strings.HasPrefix(s, "+"):
		// already international
	case strings.HasPrefix(s, "254"):
		s = "+" + s
	case len(s) == 10 && (strings.HasPrefix(s, "07") || strings.HasPrefix(s, "01")):
		s = "+254" + s[1:]
	case len(s) == 9 && (s[0] == '7' || s[0] == '1'):
		s = "+254" + s
	default:
		return "", ErrInvalidIdentifier
	}
	digits := len(s) - 1
	if digits < 8 || digits > 15 {
		return "", ErrInvalidIdentifier
	}
	return s, nil
}
