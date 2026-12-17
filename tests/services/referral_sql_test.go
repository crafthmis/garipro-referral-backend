package services_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// The referral procedures run on the dev database inside a rolled-back transaction. National ID, email
// and phone are deterministic ciphertext in production; the SQL only compares them, so readable tokens
// stand in for them here.

type referralMade struct {
	id       int
	expires  string
	replaced bool
	token    string
}

func (f *insFx) createReferral(referrer int, idType, nid string, email, phone any) referralMade {
	f.T.Helper()
	var r referralMade
	err := f.Tx.Tx.QueryRowContext(f.Ctx, `CALL public.spo_referral_create($1::integer, $2::text, $3::text, $4::text, $5::text, NULL, NULL, NULL, NULL, NULL)`,
		referrer, idType, nid, email, phone).Scan(&r.id, &r.expires, &r.replaced, &r.token)
	if err != nil {
		f.T.Fatalf("create referral %s: %v", nid, err)
	}
	return r
}

const createReferralSQL = `CALL public.spo_referral_create($1::integer, $2::text, $3::text, $4::text, $5::text, NULL, NULL, NULL, NULL, NULL)`

type verifyAnswer struct {
	Result       string `json:"result"`
	AttemptsLeft int    `json:"attempts_left"`
	ReferralID   int    `json:"referral_id"`
	IDType       string `json:"id_type"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	NID          string `json:"national_id_number"`
}

func (f *insFx) verify(hash string, email, phone, idType, nid any) verifyAnswer {
	f.T.Helper()
	raw := f.StrRow(`SELECT public.fnc_referral_verify($1::text, $2::text, $3::text, $4::text, $5::text)::text`, hash, email, phone, idType, nid)
	var a verifyAnswer
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		f.T.Fatalf("verify answer %q: %v", raw, err)
	}
	return a
}

func (f *insFx) referralStatus(id int) string {
	return f.StrRow(`SELECT status FROM public.tbl_instructor_referral WHERE referral_id = $1`, id)
}

func TestReferralCreateRules(t *testing.T) {
	f := newInsFx(t)
	inst := f.NewUser("instructor", "ref-inst", true)

	r := f.createReferral(f.creator, "national_id", "N-1", "E-1", "P-1")
	if f.referralStatus(r.id) != "open" || r.replaced || r.expires == "" {
		t.Errorf("new referral: %+v status %s", r, f.referralStatus(r.id))
	}
	// 7 days, the token hash stored (the token itself never is), the number kept apart from the type.
	days := f.StrRow(`SELECT round(extract(epoch FROM (expires_at - date_created)) / 86400)::text FROM public.tbl_instructor_referral WHERE referral_id = $1`, r.id)
	if days != "7" {
		t.Errorf("the link lasts %s days", days)
	}
	if f.StrRow(`SELECT token_hash FROM public.tbl_instructor_referral WHERE referral_id = $1`, r.id) == r.token ||
		f.StrRow(`SELECT l.code FROM public.tbl_instructor_referral r JOIN public.tbl_core_lov l ON l.lov_id = r.id_type_id WHERE r.referral_id = $1`, r.id) != "national_id" {
		t.Error("hash or ID type not stored")
	}

	// The same ID again revokes the open referral and issues a new one; only one stays open.
	r2 := f.createReferral(inst, "national_id", "N-1", nil, "P-2")
	if !r2.replaced || f.referralStatus(r.id) != "revoked" || f.referralStatus(r2.id) != "open" {
		t.Errorf("replace: %+v old %s new %s", r2, f.referralStatus(r.id), f.referralStatus(r2.id))
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_instructor_referral WHERE national_id_number = 'N-1' AND status = 'open'`) != 1 {
		t.Error("more than one open referral for one ID")
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_instructor_referral WHERE national_id_number = 'N-1'`) != 2 {
		t.Error("the revoked referral was deleted")
	}

	f.ExpectCode("P0422", "invalid_id_type", "unknown ID type", createReferralSQL, f.creator, "no_such_type", "N-2", "E", "P")
	f.ExpectCode("P0422", "contact_required", "no contact", createReferralSQL, f.creator, "national_id", "N-2", nil, nil)
	f.ExpectCode("P0422", "contact_required", "blank contacts", createReferralSQL, f.creator, "national_id", "N-2", "", "")
	f.ExpectCode("P0422", "national_id_required", "no number", createReferralSQL, f.creator, "national_id", "", "E", "P")
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = FALSE WHERE code = 'alien_id'`)
	f.ExpectCode("P0422", "invalid_id_type", "disabled ID type", createReferralSQL, f.creator, "alien_id", "N-2", "E", "P")
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = TRUE WHERE code = 'alien_id'`)
	r3 := f.createReferral(f.creator, "passport", "PASS-1", "E-3", nil)
	if f.StrRow(`SELECT l.code FROM public.tbl_instructor_referral r JOIN public.tbl_core_lov l ON l.lov_id = r.id_type_id WHERE r.referral_id = $1`, r3.id) != "passport" {
		t.Error("passport type not stored")
	}

	// A person who is already an instructor cannot be referred (the number alone is the key).
	school := f.school("Referral Rules School", "047")
	holder := f.NewUser("instructor", "ref-holder", true)
	f.Exec(`INSERT INTO public.tbl_instructor_profile (usr_id, national_id_number, id_type_id, licence_number, school_id) VALUES ($1, 'N-HELD', public.fnc_default_id_type_id(), 'L-HELD', $2)`, holder, school)
	f.ExpectCode("P0409", "already_instructor", "existing instructor", createReferralSQL, f.creator, "national_id", "N-HELD", "E", "P")
	f.ExpectCode("P0409", "already_instructor", "existing instructor, another type", createReferralSQL, f.creator, "passport", "N-HELD", "E", "P")
}

func TestReferralCap(t *testing.T) {
	f := newInsFx(t)
	inst := f.NewUser("instructor", "ref-cap", true)
	var ids []int
	for i := 0; i < 20; i++ {
		ids = append(ids, f.createReferral(inst, "national_id", fmt.Sprintf("CAP-%d", i), "E", nil).id)
	}
	f.ExpectCode("P0429", "referral_limit", "21st open referral", createReferralSQL, inst, "national_id", "CAP-X", "E", nil)
	// Replacing one of the 20 does not need a free place.
	if r := f.createReferral(inst, "national_id", "CAP-0", "E", nil); !r.replaced {
		t.Error("replacing an open referral was not marked replaced")
	}
	// An expired referral frees a place; so does a used or revoked one.
	f.Exec(`UPDATE public.tbl_instructor_referral SET expires_at = LOCALTIMESTAMP - INTERVAL '1 minute' WHERE referral_id = $1`, ids[1])
	f.createReferral(inst, "national_id", "CAP-NEW", "E", nil)
	f.ExpectCode("P0429", "referral_limit", "full again", createReferralSQL, inst, "national_id", "CAP-Y", "E", nil)
	// Staff are not limited.
	for i := 0; i < 22; i++ {
		f.createReferral(f.creator, "national_id", fmt.Sprintf("STAFF-%d", i), "E", nil)
	}
}

func TestReferralVerifyRules(t *testing.T) {
	f := newInsFx(t)
	r := f.createReferral(f.creator, "national_id", "N-V", "E-V", "P-V")

	if a := f.verify("v-unknown-token-not-in-the-table", "E-V", nil, "national_id", "N-V"); a.Result != "invalid" {
		t.Errorf("unknown token: %+v", a)
	}
	// Either contact opens the link when the ID type and number match.
	a := f.verify(r.token, "E-V", nil, "national_id", "N-V")
	if a.Result != "ok" || a.ReferralID != r.id || a.NID != "N-V" || a.Email != "E-V" || a.Phone != "P-V" || a.IDType != "national_id" {
		t.Errorf("verify by email: %+v", a)
	}
	if a := f.verify(r.token, nil, "P-V", "national_id", "N-V"); a.Result != "ok" {
		t.Errorf("verify by phone: %+v", a)
	}
	if f.IntRow(`SELECT attempts FROM public.tbl_instructor_referral WHERE referral_id = $1`, r.id) != 0 {
		t.Error("a right answer counted as a try")
	}

	// ID alone, contact alone, a wrong type, a missing part: each is a counted wrong try and says nothing about which part.
	wrong := []verifyAnswer{
		f.verify(r.token, "E-OTHER", nil, "national_id", "N-V"),
		f.verify(r.token, "E-V", nil, "national_id", "N-OTHER"),
		f.verify(r.token, "E-V", nil, "passport", "N-V"),
		f.verify(r.token, nil, nil, "national_id", "N-V"),
	}
	for i, w := range wrong {
		if w.Result != "mismatch" || w.AttemptsLeft != 4-i {
			t.Errorf("wrong try %d: %+v", i+1, w)
		}
	}
	if f.referralStatus(r.id) != "open" {
		t.Error("locked before the fifth wrong try")
	}
	// The fifth wrong try locks the link for good, even for the right answer afterwards.
	if a := f.verify(r.token, "P-OTHER", nil, "national_id", "N-V"); a.Result != "locked" {
		t.Errorf("fifth wrong try: %+v", a)
	}
	if f.referralStatus(r.id) != "locked" {
		t.Errorf("status after five wrong tries: %s", f.referralStatus(r.id))
	}
	if a := f.verify(r.token, "E-V", nil, "national_id", "N-V"); a.Result != "locked" || a.ReferralID != 0 {
		t.Errorf("right answer on a locked link: %+v", a)
	}
	// A new referral for the same ID works (the locked one is not open any more).
	r2 := f.createReferral(f.creator, "national_id", "N-V", "E-V", nil)
	if r2.replaced || f.verify(r2.token, "E-V", nil, "national_id", "N-V").Result != "ok" {
		t.Error("a new referral after a lock does not work")
	}

	// Expired, revoked and used links are 'invalid'.
	f.Exec(`UPDATE public.tbl_instructor_referral SET expires_at = LOCALTIMESTAMP - INTERVAL '1 second' WHERE referral_id = $1`, r2.id)
	if a := f.verify(r2.token, "E-V", nil, "national_id", "N-V"); a.Result != "invalid" {
		t.Errorf("expired link: %+v", a)
	}
	r3 := f.createReferral(f.creator, "national_id", "N-V3", "E-V3", nil)
	f.Exec(`CALL public.spo_referral_revoke($1::integer, $2::integer)`, r3.id, f.creator)
	if a := f.verify(r3.token, "E-V3", nil, "national_id", "N-V3"); a.Result != "invalid" {
		t.Errorf("revoked link: %+v", a)
	}
	r4 := f.createReferral(f.creator, "national_id", "N-V4", "E-V4", nil)
	f.Exec(`UPDATE public.tbl_instructor_referral SET status = 'used', used_at = LOCALTIMESTAMP WHERE referral_id = $1`, r4.id)
	if a := f.verify(r4.token, "E-V4", nil, "national_id", "N-V4"); a.Result != "invalid" {
		t.Errorf("used link: %+v", a)
	}
}

func TestReferralSubmitGate(t *testing.T) {
	f := newInsFx(t)
	school := f.school("Referral Gate School", "047")
	submit := func(email, phone, nid, idType string, approve, referral any) []any {
		return []any{"First-gate", "Last", email, phone, idType, nid, "LIC-" + nid, school, nil, nil, nil, filesJSON("image/jpeg"), approve, referral}
	}
	call := func(email, phone, nid, idType string, approve, referral any) (appID int, linked bool, usr any, err error) {
		err = f.Tx.Tx.QueryRowContext(f.Ctx, submitSQL, submit(email, phone, nid, idType, approve, referral)...).Scan(&appID, &linked, &usr)
		return
	}

	// No referral and no staff actor: the open sign-up is closed.
	f.ExpectCode("P0403", "referral_required", "no referral", submitSQL, submit("E-G", "P-G", "N-G", "national_id", nil, nil)...)
	// A referral that does not exist, or that is not open, is the same refusal.
	f.ExpectCode("P0403", "referral_required", "unknown referral", submitSQL, submit("E-G", "P-G", "N-G", "national_id", nil, 999999)...)
	ref := f.createReferral(f.creator, "passport", "N-G", "E-G", nil)
	f.Exec(`UPDATE public.tbl_instructor_referral SET expires_at = LOCALTIMESTAMP - INTERVAL '1 second' WHERE referral_id = $1`, ref.id)
	f.ExpectCode("P0403", "referral_required", "expired referral", submitSQL, submit("E-G", "P-G", "N-G", "passport", nil, ref.id)...)
	f.Exec(`UPDATE public.tbl_instructor_referral SET expires_at = LOCALTIMESTAMP + INTERVAL '1 day', status = 'revoked' WHERE referral_id = $1`, ref.id)
	f.ExpectCode("P0403", "referral_required", "revoked referral", submitSQL, submit("E-G", "P-G", "N-G", "passport", nil, ref.id)...)
	f.Exec(`UPDATE public.tbl_instructor_referral SET status = 'locked' WHERE referral_id = $1`, ref.id)
	f.ExpectCode("P0403", "referral_required", "locked referral", submitSQL, submit("E-G", "P-G", "N-G", "passport", nil, ref.id)...)
	f.Exec(`UPDATE public.tbl_instructor_referral SET status = 'open' WHERE referral_id = $1`, ref.id)

	// The referral fixes the ID type, the ID number and the contact it carries (form values are ignored);
	// the contact it lacks (the phone) comes from the form; the referral becomes used in the same transaction.
	f.ExpectCode("P0422", "phone_required", "the missing contact is required", submitSQL, submit("E-IGNORED", "", "N-IGNORED", "national_id", nil, ref.id)...)
	appID, linked, _, err := call("E-IGNORED", "P-FORM", "N-IGNORED", "national_id", nil, ref.id)
	if err != nil || linked {
		t.Fatalf("submit with a referral: %v linked=%v", err, linked)
	}
	if got := f.StrRow(`SELECT national_id_number FROM public.tbl_instructor_application WHERE app_id = $1`, appID); got != "N-G" {
		t.Errorf("application ID number %q, want the referral's N-G", got)
	}
	if got := f.StrRow(`SELECT email FROM public.tbl_instructor_application WHERE app_id = $1`, appID); got != "E-G" {
		t.Errorf("application email %q, want the referral's E-G", got)
	}
	if got := f.StrRow(`SELECT phone FROM public.tbl_instructor_application WHERE app_id = $1`, appID); got != "P-FORM" {
		t.Errorf("application phone %q, want the form's P-FORM", got)
	}
	if f.StrRow(`SELECT l.code FROM public.tbl_instructor_application a JOIN public.tbl_core_lov l ON l.lov_id = a.id_type_id WHERE a.app_id = $1`, appID) != "passport" {
		t.Error("the application did not take the referral's ID type")
	}
	if f.referralStatus(ref.id) != "used" || f.IntRow(`SELECT application_id FROM public.tbl_instructor_referral WHERE referral_id = $1`, ref.id) != appID ||
		f.IntRow(`SELECT count(*) FROM public.tbl_instructor_referral WHERE referral_id = $1 AND used_at IS NOT NULL`, ref.id) != 1 {
		t.Error("the referral was not marked used with the application")
	}
	// Single use.
	f.ExpectCode("P0403", "referral_required", "used referral", submitSQL, submit("E-G", "P-FORM2", "N-G", "passport", nil, ref.id)...)

	// A refused submission leaves the referral open (the whole transaction rolls back).
	ref2 := f.createReferral(f.creator, "national_id", "N-G2", "E-G2", "P-G2")
	f.ExpectCode("P0422", "files_required", "files missing", submitSQL, []any{"First-gate", "Last", nil, nil, "national_id", nil, "LIC-GATE2", school, nil, nil, nil, `[]`, nil, ref2.id}...)
	if f.referralStatus(ref2.id) != "open" {
		t.Error("a refused submission consumed the referral")
	}

	// Staff entry: no referral; the ID type is a code of the list (default national_id).
	_, _, usr, err := call("E-S", "P-S", "N-S", "passport", f.creator, nil)
	if err != nil || usr == nil {
		t.Fatalf("staff entry: %v usr=%v", err, usr)
	}
	if f.StrRow(`SELECT l.code FROM public.tbl_instructor_profile p JOIN public.tbl_core_lov l ON l.lov_id = p.id_type_id WHERE p.national_id_number = 'N-S'`) != "passport" {
		t.Error("the profile did not take the staff-chosen ID type")
	}
	f.ExpectCode("P0422", "invalid_id_type", "unknown ID type", submitSQL, submit("E-S2", "P-S2", "N-S2", "no_such", f.creator, nil)...)
	if _, _, _, err := call("E-S3", "P-S3", "N-S3", "", f.creator, nil); err != nil {
		t.Errorf("staff entry with the default ID type: %v", err)
	}
	if f.StrRow(`SELECT l.code FROM public.tbl_instructor_application a JOIN public.tbl_core_lov l ON l.lov_id = a.id_type_id WHERE a.national_id_number = 'N-S3'`) != "national_id" {
		t.Error("the default ID type is not national_id")
	}
}

func TestReferralListAndRevoke(t *testing.T) {
	f := newInsFx(t)
	inst := f.NewUser("instructor", "ref-list", true)
	a := f.createReferral(inst, "national_id", "N-L1", "E-L1", "P-L1")
	b := f.createReferral(inst, "national_id", "N-L2", "E-L2", nil)
	c := f.createReferral(f.creator, "passport", "N-L3", nil, "P-L3")
	f.Exec(`UPDATE public.tbl_instructor_referral SET expires_at = LOCALTIMESTAMP - INTERVAL '1 hour' WHERE referral_id = $1`, b.id)

	type list struct {
		Items []struct {
			ReferralID int    `json:"referral_id"`
			Status     string `json:"status"`
			IDType     string `json:"id_type"`
			IDTypeName string `json:"id_type_name"`
			Referrer   int    `json:"referrer_usr_id"`
			Name       string `json:"referrer_name"`
			NID        string `json:"national_id_number"`
			Token      string `json:"token_hash"`
		} `json:"items"`
		Total int `json:"total"`
	}
	query := func(referrer any, status, q, qEmail, qPhone, qNID any) list {
		raw := f.StrRow(`SELECT public.fnc_list_referrals($1::integer, $2::text, $3::text, $4::text, $5::text, $6::text, 50, 0)::text`, referrer, status, q, qEmail, qPhone, qNID)
		var l list
		if err := json.Unmarshal([]byte(raw), &l); err != nil {
			t.Fatalf("list answer: %v", err)
		}
		return l
	}
	own := query(inst, nil, nil, nil, nil, nil)
	if own.Total != 2 || len(own.Items) != 2 || own.Items[0].ReferralID != b.id || own.Items[1].ReferralID != a.id {
		t.Errorf("own list (newest first): %+v", own)
	}
	for _, it := range own.Items {
		if it.NID != "" || it.Token != "" || it.IDType != "national_id" || it.IDTypeName != "National ID" || it.Referrer != inst {
			t.Errorf("list item leaks or is wrong: %+v", it)
		}
	}
	if all := query(nil, nil, nil, nil, nil, nil); all.Total < 3 {
		t.Errorf("staff list total %d", all.Total)
	}
	if got := query(inst, "expired", nil, nil, nil, nil); got.Total != 1 || got.Items[0].ReferralID != b.id || got.Items[0].Status != "expired" {
		t.Errorf("expired filter: %+v", got)
	}
	if got := query(inst, "open", nil, nil, nil, nil); got.Total != 1 || got.Items[0].ReferralID != a.id {
		t.Errorf("open filter: %+v", got)
	}
	if got := query(nil, nil, nil, nil, nil, "N-L3"); got.Total != 1 || got.Items[0].ReferralID != c.id {
		t.Errorf("exact ID search: %+v", got)
	}
	if got := query(nil, nil, nil, "E-L1", nil, nil); got.Total != 1 || got.Items[0].ReferralID != a.id {
		t.Errorf("exact email search: %+v", got)
	}
	if got := query(nil, nil, nil, nil, "P-L3", nil); got.Total != 1 || got.Items[0].ReferralID != c.id {
		t.Errorf("exact phone search: %+v", got)
	}
	f.ExpectCode("P0422", "invalid_status", "unknown status", `SELECT public.fnc_list_referrals(NULL::integer, 'bogus'::text, NULL::text, NULL::text, NULL::text, NULL::text, 50, 0)`)

	// Revoke: an open referral once; later it is not open; an expired one is not open either.
	f.Exec(`CALL public.spo_referral_revoke($1::integer, $2::integer)`, a.id, f.creator)
	if f.referralStatus(a.id) != "revoked" || f.IntRow(`SELECT revoked_by FROM public.tbl_instructor_referral WHERE referral_id = $1`, a.id) != f.creator {
		t.Error("revoke did not record the referral")
	}
	const revoke = `CALL public.spo_referral_revoke($1::integer, $2::integer)`
	f.ExpectCode("P0409", "referral_not_open", "revoked twice", revoke, a.id, f.creator)
	f.ExpectCode("P0409", "referral_not_open", "expired referral", revoke, b.id, f.creator)
	f.ExpectCode("P0404", "referral_not_found", "unknown referral", revoke, 999999, f.creator)
}

// The link token is made inside spo_referral_create: 43 base64url characters, returned once, only its
// SHA-256 (hex) is stored, fnc_referral_verify takes the plain token, and the old overloads are gone.
func TestReferralTokenMadeInSQL(t *testing.T) {
	f := newInsFx(t)
	shape := regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	seen := map[string]bool{}
	var first referralMade
	for i := 0; i < 25; i++ {
		r := f.createReferral(f.creator, "national_id", fmt.Sprintf("TOK-%d", i), "E-T", nil)
		if !shape.MatchString(r.token) {
			t.Fatalf("token %q is not 43 base64url characters", r.token)
		}
		if seen[r.token] {
			t.Fatalf("token %q was issued twice", r.token)
		}
		seen[r.token] = true
		if i == 0 {
			first = r
		}
	}
	sum := sha256.Sum256([]byte(first.token))
	if got := f.StrRow(`SELECT token_hash FROM public.tbl_instructor_referral WHERE referral_id = $1`, first.id); got != hex.EncodeToString(sum[:]) {
		t.Errorf("stored hash %q is not the SHA-256 of the token", got)
	}
	// The plain token is stored nowhere: not in the referral row, not in the audit log.
	if f.IntRow(`SELECT count(*) FROM public.tbl_instructor_referral r WHERE r::text LIKE '%' || $1 || '%'`, first.token) != 0 {
		t.Error("the plain token is in the referral row")
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_audit_log a WHERE a::text LIKE '%' || $1 || '%'`, first.token) != 0 {
		t.Error("the plain token is in the audit log")
	}

	// Verify takes the plain token. The stored hash is not a token; a wrong or altered token is 'invalid'.
	if a := f.verify(first.token, "E-T", nil, "national_id", "TOK-0"); a.Result != "ok" || a.ReferralID != first.id {
		t.Errorf("verify with the plain token: %+v", a)
	}
	for _, bad := range []string{hex.EncodeToString(sum[:]), first.token[:42] + "x", "", strings.Repeat("A", 43)} {
		if a := f.verify(bad, "E-T", nil, "national_id", "TOK-0"); a.Result != "invalid" {
			t.Errorf("verify with %q: %+v", bad, a)
		}
	}
	if f.IntRow(`SELECT attempts FROM public.tbl_instructor_referral WHERE referral_id = $1`, first.id) != 0 {
		t.Error("an unknown token counted as a try on a real referral")
	}
	if f.BoolRow(`SELECT public.fnc_referral_verify(NULL, 'E-T', NULL, 'national_id', 'TOK-0') ->> 'result' = 'invalid'`) != true {
		t.Error("a NULL token must be invalid")
	}

	// Replacing a referral issues a different token and the old one stops working.
	again := f.createReferral(f.creator, "national_id", "TOK-0", "E-T", nil)
	if again.token == first.token || !again.replaced {
		t.Errorf("replacement: %+v", again)
	}
	if a := f.verify(first.token, "E-T", nil, "national_id", "TOK-0"); a.Result != "invalid" {
		t.Errorf("the replaced link still works: %+v", a)
	}
	if a := f.verify(again.token, "E-T", nil, "national_id", "TOK-0"); a.Result != "ok" {
		t.Errorf("the new link: %+v", a)
	}
}

func TestOldReferralSignaturesAreGone(t *testing.T) {
	f := newInsFx(t)
	if f.IntRow(`SELECT count(*) FROM pg_proc WHERE proname = 'spo_referral_create' AND pg_get_function_identity_arguments(oid) LIKE '%p_token_hash%'`) != 0 {
		t.Error("the spo_referral_create overload with p_token_hash still exists")
	}
	if f.IntRow(`SELECT count(*) FROM pg_proc WHERE proname = 'spo_referral_create'`) != 1 {
		t.Error("spo_referral_create must have exactly one definition")
	}
	if f.IntRow(`SELECT count(*) FROM pg_proc WHERE proname = 'fnc_referral_verify' AND pg_get_function_identity_arguments(oid) LIKE '%p_token_hash%'`) != 0 ||
		f.IntRow(`SELECT count(*) FROM pg_proc WHERE proname = 'fnc_referral_verify'`) != 1 {
		t.Error("fnc_referral_verify with the hash argument still exists")
	}
	if f.IntRow(`SELECT count(*) FROM pg_proc WHERE proname = 'spo_instructor_application_submit'`) != 1 ||
		f.IntRow(`SELECT count(*) FROM pg_proc WHERE proname = 'spo_instructor_application_submit' AND pg_get_function_identity_arguments(oid) LIKE '%p_referral_id%'`) != 1 {
		t.Error("the staff-only 14 argument spo_instructor_application_submit still exists")
	}
}
