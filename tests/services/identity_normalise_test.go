package services_test

import (
	"testing"

	"referral.garipro.com/services"
)

func TestNormalizeIdentity(t *testing.T) {
	if got := services.NormalizeNationalID("  12 34\t5678 \n"); got != "12345678" {
		t.Errorf("national id: %q", got)
	}
	if got := services.NormalizeLicenceNumber(" dl / 123-ab "); got != "DL123AB" {
		t.Errorf("licence: %q", got)
	}
	if a, b := services.NormalizeLicenceNumber("RTL-90211"), services.NormalizeLicenceNumber("rtl 90211/"); a != "RTL90211" || b != "RTL90211" {
		t.Errorf("licence clash forms: %q %q", a, b)
	}
	if got := services.NormalizeNationalID("   "); got != "" {
		t.Errorf("blank: %q", got)
	}
}

func TestValidNationalID(t *testing.T) {
	cases := map[string]bool{
		"1234": false, "12345": true, "AB12345678": true, "12345678901234567890": true,
		"123456789012345678901": false, "12-345": false, "abc12": false, "": false,
	}
	for in, want := range cases {
		if got := services.ValidNationalID(in); got != want {
			t.Errorf("ValidNationalID(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestValidLicenceNumber(t *testing.T) {
	cases := map[string]bool{
		"AB": false, "ABC": true, "DL/123-AB": false, "DL123AB": true, "DL 123": false, "dl123": false,
		"123456789012345678901234567890": true, "1234567890123456789012345678901": false, "AB_1": false,
	}
	for in, want := range cases {
		if got := services.ValidLicenceNumber(in); got != want {
			t.Errorf("ValidLicenceNumber(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestValidateIdentityHelpers(t *testing.T) {
	n, msg := services.ValidateNationalID(" 12 345 678 ")
	if n != "12345678" || msg != "" {
		t.Errorf("valid national id: %q %q", n, msg)
	}
	if _, msg := services.ValidateNationalID(" "); msg == "" {
		t.Error("blank national id accepted")
	}
	if _, msg := services.ValidateNationalID("1-2-3-4-5"); msg == "" {
		t.Error("national id with dashes accepted")
	}
	l, msg := services.ValidateLicenceNumber("rtl-90211")
	if l != "RTL90211" || msg != "" {
		t.Errorf("valid licence: %q %q", l, msg)
	}
	if _, msg := services.ValidateLicenceNumber("a"); msg == "" {
		t.Error("short licence accepted")
	}
}
