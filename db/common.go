package db

import (
	"crypto/sha512"
	"errors"
	"fmt"
	"os"
)

// EncryptionConfig defines global encryption settings
var EncryptionConfig = struct {
	SecretKey        string
	SecretIV         string
	EncryptionMethod string

	// Cache of derived key and IV
	Key []byte
	IV  []byte

	// Fields to encrypt
	GlobalEncryptedFields   map[string]bool
	FunctionEncryptedFields map[string]map[string]bool
}{
	// Default values - to be overridden during init
	GlobalEncryptedFields: map[string]bool{
		"p_email":              true,
		"p_phone":              true,
		"p_password":           true,
		"p_otp_code":           true,
		"phone":                true,
		"email":                true,
		"student_email":        true,
		"password":             true,
		"otp_code":             true,
		"p_national_id_number": true,
		"national_id_number":   true,
		// Instructor licence number (not p_licence_number, which the school procedures use for the
		// school licence): deterministic ciphertext, normalised in Go before it is encrypted.
		"p_instructor_licence_number": true,
		"instructor_licence_number":   true,
		// Search tests of the staff lists (instructor applications and instructors): exact values compared
		// as ciphertext, never sent in the clear.
		"p_q_email":              true,
		"p_q_phone":              true,
		"p_q_national_id_number": true,
		"p_q_licence_number":     true,
		// Document ID number of a user (2026-11-20): stored as deterministic ciphertext (unique per school, compared as
		// ciphertext); trimmed, upper cased and checked against its type pattern in Go BEFORE it is encrypted.
		"p_document_id_number": true,
		"document_id_number":   true,
		// Student search alternates (2026-11-21, fnc_search_students): the email as typed and the other forms of a
		// Kenyan mobile, compared as ciphertext exactly like p_email / p_phone.
		"p_email_alt":   true,
		"p_phone_alt_1": true,
		"p_phone_alt_2": true,
		"p_phone_alt_3": true,
		// School payment accounts (Stage B): the account number is stored encrypted, both as the
		// p_account_number procedure param and as the account_number key the functions return.
		// Only plain string values are encrypted (pass nil, never a *string or "", when absent).
		"p_account_number": true,
		"account_number":   true,
		// Voucher codes (Stage D): stored as deterministic ciphertext so lookups compare ciphertext.
		// Only the student function and the internal secret function return a voucher_code key.
		"p_voucher_code": true,
		"voucher_code":   true,
		// Payout details (R4): the M-Pesa number and the KRA PIN are stored as deterministic ciphertext. The map
		// serves both directions: shouldEncrypt checks the exact name, so the p_ names encrypt the procedure
		// parameters and the plain names decrypt the keys of the JSON the functions return.
		"p_mpesa_phone":        true,
		"mpesa_phone":          true,
		"p_kra_pin":            true,
		"kra_pin":              true,
		"previous_mpesa_phone": true,
		// Student invites (R3): the invited student's phone is deterministic ciphertext (the same form as the
		// account phone, so the purchase attribution compares it), in the procedure params and the function results.
		"p_student_phone": true,
		"student_phone":   true,
	},

	FunctionEncryptedFields: map[string]map[string]bool{
		// Will be populated during init
	},
}

// Constants for return types
const (
	ReturnTypeStruct = "struct"
	ReturnTypeJSON   = "json"
	ReturnTypeScalar = "scalar"
)

// ResponseOption defines options for database function calls
type ResponseOption struct {
	// Response format: "struct", "json", "scalar"
	ReturnType string

	// Additional field paths to encrypt/decrypt for this call
	AdditionalEncryptedFields map[string]bool
}

// DefaultResponseOption returns the default options
func DefaultResponseOption() ResponseOption {
	return ResponseOption{
		ReturnType: ReturnTypeStruct,
	}
}

func JsonResponseOption() ResponseOption {
	return ResponseOption{
		ReturnType: ReturnTypeJSON,
	}
}

// AsJSON sets the response type to JSON
func (o ResponseOption) AsJSON() ResponseOption {
	o.ReturnType = ReturnTypeJSON
	return o
}

// AsStruct sets the response type to struct
func (o ResponseOption) AsStruct() ResponseOption {
	o.ReturnType = ReturnTypeStruct
	return o
}

// AsScalar sets the response type to scalar
func (o ResponseOption) AsScalar() ResponseOption {
	o.ReturnType = ReturnTypeScalar
	return o
}

// WithAdditionalEncryptedFields adds fields to encrypt/decrypt
func (o ResponseOption) WithAdditionalEncryptedFields(fields map[string]bool) ResponseOption {
	o.AdditionalEncryptedFields = fields
	return o
}

// init function to set up encryption from environment
func init() {
	// Load encryption settings from environment
	EncryptionConfig.SecretKey = os.Getenv("ENCRYPTION_KEY")
	EncryptionConfig.SecretIV = os.Getenv("ENCRYPTION_IV")
	EncryptionConfig.EncryptionMethod = os.Getenv("ENCRYPTION_METHOD")

	// Debug logging
	fmt.Printf("Encryption Config - Key present: %v, IV present: %v, Method: %s\n",
		EncryptionConfig.SecretKey != "",
		EncryptionConfig.SecretIV != "",
		EncryptionConfig.EncryptionMethod)

	if EncryptionConfig.EncryptionMethod == "" {
		EncryptionConfig.EncryptionMethod = "aes-256-cbc"
	}

	// Derive key and IV
	if EncryptionConfig.SecretKey != "" && EncryptionConfig.SecretIV != "" {
		// Generate key and IV using crypto/sha512 similar to JS implementation
		keyHash := sha512.Sum512([]byte(EncryptionConfig.SecretKey))
		EncryptionConfig.Key = append([]byte(nil), keyHash[:32]...) // First 32 bytes for AES-256

		ivHash := sha512.Sum512([]byte(EncryptionConfig.SecretIV))
		EncryptionConfig.IV = append([]byte(nil), ivHash[:16]...) // 16 bytes for AES block size

		// Debug logging for derived values
		fmt.Printf("Derived Key length: %d, IV length: %d\n",
			len(EncryptionConfig.Key),
			len(EncryptionConfig.IV))
	} else {
		fmt.Println("Warning: Encryption key or IV not set in environment variables")
	}
}

// InitializeEncryption manually initializes the encryption configuration
// This can be called after setting environment variables
func InitializeEncryption() {
	// Load encryption settings from environment
	EncryptionConfig.SecretKey = os.Getenv("ENCRYPTION_KEY")
	EncryptionConfig.SecretIV = os.Getenv("ENCRYPTION_IV")
	EncryptionConfig.EncryptionMethod = os.Getenv("ENCRYPTION_METHOD")

	// Debug logging
	fmt.Printf("Encryption Config - Key present: %v, IV present: %v, Method: %s\n",
		EncryptionConfig.SecretKey != "",
		EncryptionConfig.SecretIV != "",
		EncryptionConfig.EncryptionMethod)

	if EncryptionConfig.EncryptionMethod == "" {
		EncryptionConfig.EncryptionMethod = "aes-256-cbc"
	}

	// Derive key and IV
	if EncryptionConfig.SecretKey != "" && EncryptionConfig.SecretIV != "" {
		// Generate key and IV using crypto/sha512 similar to JS implementation
		keyHash := sha512.Sum512([]byte(EncryptionConfig.SecretKey))
		EncryptionConfig.Key = append([]byte(nil), keyHash[:32]...) // First 32 bytes for AES-256

		ivHash := sha512.Sum512([]byte(EncryptionConfig.SecretIV))
		EncryptionConfig.IV = append([]byte(nil), ivHash[:16]...) // 16 bytes for AES block size

		// Debug logging for derived values
		fmt.Printf("Derived Key length: %d, IV length: %d\n",
			len(EncryptionConfig.Key),
			len(EncryptionConfig.IV))
	} else {
		fmt.Println("Warning: Encryption key or IV not set in environment variables")
	}
}

// ErrEncryptionInactive is returned by EncryptionActive when field encryption cannot run, so
// callers refuse to store secrets (they map it to HTTP 500 encryption_unavailable).
var ErrEncryptionInactive = errors.New("field encryption is not active")

// EncryptionActive runs a round-trip self test and returns an error when encryption is not
// initialised (key or IV missing) or does not round-trip. EncryptString passes plain text
// through when no key is set, so callers storing secrets must check this first.
func EncryptionActive() error {
	if EncryptionConfig.SecretKey == "" || EncryptionConfig.SecretIV == "" {
		InitializeEncryption()
	}
	if len(EncryptionConfig.Key) != 32 || len(EncryptionConfig.IV) != 16 {
		return ErrEncryptionInactive
	}
	const probe = "garipro-encryption-self-test"
	enc, err := EncryptString(probe)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrEncryptionInactive, err)
	}
	if enc == probe {
		return ErrEncryptionInactive
	}
	dec, err := DecryptString(enc)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrEncryptionInactive, err)
	}
	if dec != probe {
		return fmt.Errorf("%w: round trip mismatch", ErrEncryptionInactive)
	}
	return nil
}

// Names of the bound parameters that carry the raw AES key material to SQL (voucher code
// generation encrypts inside the database). They are never logged or put in an error.
const (
	ParamEncryptionKey = "p_encryption_key"
	ParamEncryptionIV  = "p_encryption_iv"
)

// EncryptionKeyParams returns the two procedure parameters that hand the RAW ENCRYPTION_KEY and
// ENCRYPTION_IV strings to the database. The database derives the AES key and IV from them with
// SHA-512 exactly as InitializeEncryption does. The names are not in GlobalEncryptedFields, so the
// values pass through the call helpers untouched. The error wraps ErrEncryptionInactive when
// encryption is not working and never contains the key material.
func EncryptionKeyParams() ([]OrderedParam, error) {
	if err := EncryptionActive(); err != nil {
		return nil, err
	}
	return []OrderedParam{
		{Name: ParamEncryptionKey, Value: EncryptionConfig.SecretKey},
		{Name: ParamEncryptionIV, Value: EncryptionConfig.SecretIV},
	}, nil
}
