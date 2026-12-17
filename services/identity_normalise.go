package services

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
)

// Length limits of the identity values (after normalising).
const (
	NationalIDMin    = 5
	NationalIDMax    = 20
	LicenceNumberMin = 3
	LicenceNumberMax = 30
)

// normaliseIdentity trims, removes ALL whitespace and upper-cases a value.
func normaliseIdentity(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// NormalizeNationalID returns the national ID in its stored form: no whitespace, upper case. Call it
// before the value reaches the db layer, which encrypts it deterministically.
func NormalizeNationalID(s string) string { return normaliseIdentity(s) }

// NormalizeLicenceNumber returns the instructor licence number in its stored form: upper case with
// spaces, hyphens and slashes removed ("rtl-90211" and "RTL 90211/" are the same number).
func NormalizeLicenceNumber(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' || r == '/' {
			return -1
		}
		return unicode.ToUpper(r)
	}, s)
}

// ValidNationalID reports whether an already normalised national ID is 5-20 characters of A-Z0-9.
func ValidNationalID(s string) bool {
	if len(s) < NationalIDMin || len(s) > NationalIDMax {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// ValidLicenceNumber reports whether an already normalised licence number is 3-30 characters of
// A-Z0-9.
func ValidLicenceNumber(s string) bool {
	if len(s) < LicenceNumberMin || len(s) > LicenceNumberMax {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// ValidateNationalID normalises the value and checks it. It returns the normalised value and a
// field message ("" when valid).
func ValidateNationalID(s string) (normalised, message string) {
	n := NormalizeNationalID(s)
	switch {
	case n == "":
		return n, "The national ID number is required"
	case !ValidNationalID(n):
		return n, "The national ID number must be 5 to 20 letters or digits"
	}
	return n, ""
}

// ValidateLicenceNumber normalises the value and checks it. It returns the normalised value and a
// field message ("" when valid).
func ValidateLicenceNumber(s string) (normalised, message string) {
	n := NormalizeLicenceNumber(s)
	switch {
	case n == "":
		return n, "The licence number is required"
	case !ValidLicenceNumber(n):
		return n, "The licence number must be 3 to 30 letters or digits (spaces, hyphens and slashes are ignored)"
	}
	return n, ""
}

// ValidateIdentityPattern normalises an ID number (whitespace removed, upper case) and checks it
// against the pattern of its ID type (a regular expression read from the identification_documents
// list). typeName and hint only shape the message. It returns the normalised value and a field
// message ("" when valid).
func ValidateIdentityPattern(pattern, typeName, hint, value string) (normalised, message string) {
	n := normaliseIdentity(value)
	label := strings.TrimSpace(typeName)
	if label == "" {
		label = "ID"
	}
	if n == "" {
		return n, "The " + label + " number is required"
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return n, "The " + label + " number cannot be checked right now"
	}
	if !re.MatchString(n) {
		msg := "The " + label + " number is not valid"
		if h := strings.TrimSpace(hint); h != "" {
			msg += " (" + h + ")"
		}
		return n, msg
	}
	return n, ""
}

// ValidateIdentity normalises the ID number and checks it against the pattern of the ID type typeCode
// (read from the identification_documents list; empty = national_id). problem is a field error
// (id_type for an unknown or disabled type, national_id_number for a bad number) or nil when valid;
// err is a database failure.
func ValidateIdentity(ctx *gin.Context, typeCode, value string) (normalised string, problem *InstructorFieldError, err error) {
	typ, meta, err := FindIDType(ctx, typeCode)
	if err != nil {
		return "", nil, err
	}
	if typ == nil {
		return normaliseIdentity(value), &InstructorFieldError{Field: "id_type", Message: "Choose a valid ID type"}, nil
	}
	n, msg := ValidateIdentityPattern(meta.Pattern, typ.Name, meta.Hint, value)
	if msg != "" {
		return n, &InstructorFieldError{Field: "national_id_number", Message: msg}, nil
	}
	return n, nil, nil
}
