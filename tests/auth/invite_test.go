package auth_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"referral.garipro.com/auth"
)

func TestInviteCodeShapeAndAlphabet(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		code, err := auth.GenerateInviteCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != 10 {
			t.Fatalf("code %q has %d characters, want 10", code, len(code))
		}
		if strings.ContainsAny(code, "0O1IL") {
			t.Fatalf("code %q holds a look-alike character (0 O 1 I L)", code)
		}
		if code != strings.ToUpper(code) {
			t.Fatalf("code %q is not upper case", code)
		}
		if !auth.ValidInviteCodeFormat(code) {
			t.Fatalf("a generated code %q fails its own format check", code)
		}
		seen[code] = true
	}
	// 31^10 possibilities: 2000 draws that collide would mean the source is not random.
	if len(seen) != 2000 {
		t.Fatalf("%d distinct codes in 2000 draws", len(seen))
	}
}

func TestInviteCodesDiffer(t *testing.T) {
	a, _ := auth.GenerateInviteCode()
	b, _ := auth.GenerateInviteCode()
	if a == b {
		t.Fatalf("two codes are equal: %q", a)
	}
}

func TestInviteCodeUsesEveryAlphabetCharacter(t *testing.T) {
	want := "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	got := map[rune]bool{}
	for i := 0; i < 3000; i++ {
		code, _ := auth.GenerateInviteCode()
		for _, r := range code {
			got[r] = true
		}
	}
	for _, r := range want {
		if !got[r] {
			t.Errorf("character %q never drawn in 30000 characters", r)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d distinct characters drawn, want %d", len(got), len(want))
	}
}

func TestHashInviteCodeIsStableSHA256Hex(t *testing.T) {
	sum := sha256.Sum256([]byte("ABCDEFGHJK"))
	want := hex.EncodeToString(sum[:])
	if got := auth.HashInviteCode("ABCDEFGHJK"); got != want || len(got) != 64 {
		t.Fatalf("hash %q, want %q", got, want)
	}
	if auth.HashInviteCode("ABCDEFGHJK") != auth.HashInviteCode("ABCDEFGHJK") {
		t.Fatal("the hash is not stable")
	}
	if auth.HashInviteCode("ABCDEFGHJK") == auth.HashInviteCode("ABCDEFGHJM") {
		t.Fatal("two codes share a hash")
	}
	if got := auth.HashInviteCode("ABCDEFGHJK"); got != strings.ToLower(got) {
		t.Fatalf("hash %q is not lower-case hex", got)
	}
}

func TestValidInviteCodeFormat(t *testing.T) {
	for _, c := range []struct {
		code string
		ok   bool
	}{
		{"ABCDEFGHJK", true},
		{"2345678923", true},
		{"MNPQRSTUVW", true},
		{"", false},
		{"ABCDEFGHJ", false},
		{"ABCDEFGHJKM", false},
		{"abcdefghjk", false}, // the caller upper-cases first
		{"ABCDEFGHJ0", false},
		{"ABCDEFGHJO", false},
		{"ABCDEFGHJ1", false},
		{"ABCDEFGHJI", false},
		{"ABCDEFGHJL", false},
		{"ABCDEFGH K", false},
		{"ABCDEFGHJ-", false},
		{" ABCDEFGHJ", false},
		{"ABCDEFGHJ\n", false},
		{"ÄBCDEFGHJK", false},
	} {
		if got := auth.ValidInviteCodeFormat(c.code); got != c.ok {
			t.Errorf("ValidInviteCodeFormat(%q) = %v, want %v", c.code, got, c.ok)
		}
	}
}
