package db_test

import (
	"testing"

	"referral.garipro.com/db"
	"referral.garipro.com/tests/testutil"
)

// The M-Pesa number and the KRA PIN of an earner are stored as deterministic ciphertext: the p_ parameter
// names encrypt on the way in, the plain names (and previous_mpesa_phone) decrypt the JSON the functions return.
func TestPayoutDetailNamesAreEncryptedAndRoundTrip(t *testing.T) {
	testutil.OpenDB(t) // loads the encryption key and IV the same way the other database tests do
	for _, name := range []string{"p_mpesa_phone", "mpesa_phone", "p_kra_pin", "kra_pin", "previous_mpesa_phone"} {
		if !db.EncryptionConfig.GlobalEncryptedFields[name] {
			t.Errorf("%s is not in the encrypted field names", name)
		}
	}
	for _, plain := range []string{"+254712345678", "+254112345678", "A123456789B"} {
		enc, err := db.EncryptString(plain)
		if err != nil || enc == "" || enc == plain {
			t.Fatalf("encrypt %q: %q, %v", plain, enc, err)
		}
		again, _ := db.EncryptString(plain)
		if again != enc {
			t.Errorf("%q does not encrypt deterministically (the procedures compare stored values)", plain)
		}
		back, err := db.DecryptString(enc)
		if err != nil || back != plain {
			t.Fatalf("decrypt of %q gave %q, %v", plain, back, err)
		}
	}
	a, _ := db.EncryptString("+254712345678")
	b, _ := db.EncryptString("+254712345679")
	if a == b {
		t.Error("two different numbers share one ciphertext")
	}
	if len(a) > 500 {
		t.Errorf("the ciphertext is %d characters, longer than the VARCHAR(500) column", len(a))
	}
}
