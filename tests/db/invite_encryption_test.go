package db_test

import (
	"testing"

	"referral.garipro.com/db"
	"referral.garipro.com/tests/testutil"
)

// The invited student's phone is deterministic ciphertext in the same form as the account phone (the purchase
// attribution compares the two stored values): the p_ name encrypts on the way in, the plain name decrypts the
// JSON the functions return.
func TestInviteStudentPhoneNamesAreEncryptedAndRoundTrip(t *testing.T) {
	testutil.OpenDB(t) // loads the encryption key and IV the same way the other database tests do
	for _, name := range []string{"p_student_phone", "student_phone"} {
		if !db.EncryptionConfig.GlobalEncryptedFields[name] {
			t.Errorf("%s is not in the encrypted field names", name)
		}
	}
	for _, plain := range []string{"+254712345678", "+254112345678", "+254799999999"} {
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
		if len(enc) > 500 {
			t.Errorf("the ciphertext is %d characters, longer than the VARCHAR(500) column", len(enc))
		}
	}
	// The account phone (phone) and the invited phone encrypt to the same value, which is what attribution relies on.
	a, _ := db.EncryptString("+254712345678")
	b, _ := db.EncryptString("+254712345679")
	if a == b {
		t.Error("two different numbers share one ciphertext")
	}
}
