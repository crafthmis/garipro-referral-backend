package services_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The referral service round trip runs against the dev database through the real db layer (encryption
// included), so it COMMITS; every row it creates carries the name prefix "RefTest" (users, schools) or
// the code prefix "rt_" (list values) and is removed by the cleanup. Storage and the notice sender are
// swapped: nothing real is sent or stored.

func cleanupRef(conn *sql.DB, auditBaseline int64) {
	stmts := []string{
		`DELETE FROM public.tbl_instructor_referral WHERE referrer_usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'RefTest%')`,
		`DELETE FROM public.tbl_instructor_application_file WHERE app_id IN (SELECT app_id FROM public.tbl_instructor_application WHERE first_name LIKE 'RefTest%')`,
		`DELETE FROM public.tbl_instructor_application_edit WHERE app_id IN (SELECT app_id FROM public.tbl_instructor_application WHERE first_name LIKE 'RefTest%')`,
		`DELETE FROM public.tbl_instructor_application WHERE first_name LIKE 'RefTest%'`,
		`DELETE FROM public.tbl_instructor_placement_change WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'RefTest%')`,
		`DELETE FROM public.tbl_instructor_profile WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'RefTest%')`,
		`DELETE FROM public.tbl_school_edit WHERE school_id IN (SELECT school_id FROM public.tbl_school_registry WHERE name LIKE 'RefTest %')`,
		`DELETE FROM public.tbl_school_registry WHERE name LIKE 'RefTest %'`,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'RefTest%')`,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'RefTest%'`,
		`DELETE FROM public.tbl_core_lov WHERE code LIKE 'rt\_%'`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
	conn.Exec(`DELETE FROM public.tbl_audit_log WHERE audit_id > $1`, auditBaseline)
}

func code(t *testing.T, err error) (int, string, map[string]any) {
	t.Helper()
	var ie *services.InstructorError
	if !errors.As(err, &ie) {
		t.Fatalf("not an instructor error: %v", err)
	}
	return ie.Status, ie.Code, ie.Data
}

func tokenIn(t *testing.T, text string) string {
	t.Helper()
	m := regexp.MustCompile(`/apply\?ref=([A-Za-z0-9_-]{43})`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no link in the notice: %q", text)
	}
	return m[1]
}

func TestMasks(t *testing.T) {
	for in, want := range map[string]string{"john@example.com": "j***@example.com", "a@b.co": "a***@b.co", "weird": "***"} {
		if got := services.MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"+254712123606": "0712***606", "+254112345678": "0112***678", "+12025550123": "+120***123", "123": "***"} {
		if got := services.MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAppBaseURL(t *testing.T) {
	t.Setenv("APP_BASE_URL", "")
	t.Setenv("GO_ENV", "development")
	if got := services.AppBaseURL(); got != "http://localhost:3611" {
		t.Errorf("development default: %q", got)
	}
	t.Setenv("GO_ENV", "production")
	if got := services.AppBaseURL(); got != "https://referral.garipro.com" {
		t.Errorf("production default: %q", got)
	}
	t.Setenv("APP_BASE_URL", " https://app.example.invalid// ")
	if got := services.AppBaseURL(); got != "https://app.example.invalid" {
		t.Errorf("from the environment: %q", got)
	}
	if got := services.ReferralLink("tok"); got != "https://app.example.invalid/apply?ref=tok" {
		t.Errorf("link: %q", got)
	}
}

func TestReferralServiceFlow(t *testing.T) {
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	var baseline int64
	conn.QueryRow(`SELECT COALESCE(max(audit_id), 0) FROM public.tbl_audit_log`).Scan(&baseline)
	cleanupRef(conn, baseline)
	t.Cleanup(func() { cleanupRef(conn, baseline) })
	t.Setenv("JWT_SECRET_KEY", "ref-test-secret-ref-test-secret-0123")
	t.Setenv("APP_BASE_URL", "https://app.example.invalid")

	log := &noticeLog{}
	smsFails := false
	restore := services.SetNoticeSenderForTest(services.NoticeSender{
		Email: func(to, subject, body string) error {
			log.mu.Lock()
			log.emails = append(log.emails, sentNotice{to, subject, body})
			log.mu.Unlock()
			return nil
		},
		SMS: func(phone, message string) error {
			if smsFails {
				return errors.New("sms gateway down")
			}
			log.mu.Lock()
			log.sms = append(log.sms, sentNotice{phone, "", message})
			log.mu.Unlock()
			return nil
		},
	})
	t.Cleanup(restore)

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	digits := stamp[len(stamp)-9:]

	newUser := func(role, first string) uint {
		var id int
		if err := conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ($1, 'Ref', $2, $2, $3) RETURNING usr_id`,
			first, "reftest-user-"+first+digits, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role)
		return uint(id)
	}
	instructor := newUser("instructor", "RefTestInstructor")
	admin := newUser("admin", "RefTestAdmin")

	str := func(s string) *string { return &s }
	persons := 0
	newPerson := func(tag string) (nid, email, phone string) {
		persons++
		return "RT" + tag + digits, "reftest" + strings.ToLower(tag) + digits + "@example.invalid", fmt.Sprintf("07%d%s", persons, digits[:7])
	}

	// Validation: nothing is stored and no notice goes out.
	nid, email, phone := newPerson("A")
	bad := []struct {
		req   models.CreateReferralRequest
		field string
	}{
		{models.CreateReferralRequest{IDNumber: nid, Email: &email}, "id_type"},
		{models.CreateReferralRequest{IDType: "national_id", IDNumber: "ab", Email: &email}, "id_number"},
		{models.CreateReferralRequest{IDType: "national_id", IDNumber: nid}, "email"},
		{models.CreateReferralRequest{IDType: "national_id", IDNumber: nid, Email: str("not-an-email")}, "email"},
		{models.CreateReferralRequest{IDType: "national_id", IDNumber: nid, Phone: str("12")}, "phone"},
		{models.CreateReferralRequest{IDType: "no_such_type", IDNumber: nid, Email: &email}, "id_type"},
		{models.CreateReferralRequest{IDType: "national_id", IDNumber: nid, Email: &email, FirstName: str(strings.Repeat("n", 101))}, "first_name"},
	}
	for _, c := range bad {
		_, err := services.CreateReferral(ctx, instructor, c.req)
		status, cd, data := code(t, err)
		found := false
		for _, f := range data["fields"].([]services.InstructorFieldError) {
			found = found || f.Field == c.field
		}
		if status != 422 || cd != "validation_failed" || !found {
			t.Errorf("%+v: %d %s %v, want a 422 on %s", c.req, status, cd, data, c.field)
		}
	}
	if len(log.emails) != 0 || len(log.sms) != 0 {
		t.Error("a refused referral sent a notice")
	}

	// Create as an instructor: both channels carry the link; the answer never holds it.
	first := "RefTest Ann"
	res, err := services.CreateReferral(ctx, instructor, models.CreateReferralRequest{IDType: "national_id", IDNumber: " " + strings.ToLower(nid) + " ", Email: str(strings.ToUpper(email)), Phone: &phone, FirstName: &first})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.Status != "open" || res.Replaced || !res.Notified.Email || !res.Notified.SMS || res.ReferralID == 0 || res.ExpiresAt == "" {
		t.Fatalf("create answer: %+v", res)
	}
	phoneE164 := "+254" + phone[1:]
	if len(log.emailTo(email)) != 1 || log.smsTo(phoneE164) != 1 {
		t.Fatalf("notices: email %d sms %d", len(log.emailTo(email)), log.smsTo(phoneE164))
	}
	body := log.emailTo(email)[0].body
	token := tokenIn(t, body)
	if !strings.Contains(body, "https://app.example.invalid/apply?ref="+token) {
		t.Errorf("the link does not start with APP_BASE_URL: %q", body)
	}
	assertNoIdentity(t, body, nid)
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), token) || strings.Contains(string(raw), "ref=") || strings.Contains(string(raw), "link") {
		t.Errorf("the create answer carries the link: %s", raw)
	}
	var stored, storedNID string
	conn.QueryRow(`SELECT token_hash, national_id_number FROM public.tbl_instructor_referral WHERE referral_id = $1`, res.ReferralID).Scan(&stored, &storedNID)
	if stored == token || strings.Contains(stored, token) || len(stored) != 64 || storedNID == strings.ToUpper(nid) || storedNID == "" {
		t.Errorf("the token is stored or the ID number is in the clear (hash %d chars)", len(stored))
	}
	sum := sha256.Sum256([]byte(token))
	wantHash := hex.EncodeToString(sum[:])
	if stored != wantHash {
		t.Error("the stored hash is not the SHA-256 of the token")
	}

	// Verification: ID alone and contact alone are wrong tries; the right pair (either contact) passes.
	verify := func(tok, contact, idType, id string) (*models.VerifyReferralResult, error) {
		return services.VerifyReferral(ctx, models.VerifyReferralRequest{Token: tok, Contact: contact, IDType: idType, IDNumber: id})
	}
	for i, c := range []struct{ contact, idType, id string }{
		{"someone@example.invalid", "national_id", nid},
		{email, "national_id", "RTWRONG123"},
		{email, "passport", nid},
		{"garbage", "national_id", nid},
	} {
		_, err := verify(token, c.contact, c.idType, c.id)
		status, cd, data := code(t, err)
		if status != 422 || cd != "referral_mismatch" || data["attempts_left"] != 4-i {
			t.Errorf("wrong try %d: %d %s %v", i+1, status, cd, data)
		}
	}
	ok, err := verify(token, phone, "national_id", " "+strings.ToLower(nid))
	if err != nil {
		t.Fatalf("verify by phone: %v", err)
	}
	if ok.ExpiresInSeconds != 1800 || ok.Prefill.IDType != "national_id" || ok.Prefill.IDNumber != strings.ToUpper(nid) ||
		ok.Prefill.Email == nil || *ok.Prefill.Email != email || ok.Prefill.Phone == nil || *ok.Prefill.Phone != phoneE164 ||
		ok.Prefill.FirstName == nil || *ok.Prefill.FirstName != first {
		t.Errorf("prefill: %+v", ok)
	}
	if id, err := auth.ParseApplyToken(ok.ApplyToken, time.Now()); err != nil || id != res.ReferralID {
		t.Errorf("apply token: %d %v", id, err)
	}
	if _, err := verify(token, email, "national_id", nid); err != nil {
		t.Errorf("verify by email: %v", err)
	}
	// Bad shape and unknown tokens are the same plain link_invalid.
	other := strings.Repeat("Zq9-", 10) + "abc"
	for _, tok := range []string{"", "short", other} {
		if status, cd, _ := code(t, func() error { _, err := verify(tok, email, "national_id", nid); return err }()); status != 404 || cd != "link_invalid" {
			t.Errorf("token %q: %d %s", tok, status, cd)
		}
	}

	// Five wrong tries lock the link for good (the fifth answers locked), also against the right answer.
	nid2, email2, _ := newPerson("B")
	res2, err := services.CreateReferral(ctx, admin, models.CreateReferralRequest{IDType: "passport", IDNumber: nid2, Email: &email2})
	if err != nil || res2.Notified.SMS {
		t.Fatalf("create 2: %v %+v", err, res2)
	}
	token2 := tokenIn(t, log.emailTo(email2)[0].body)
	for i := 1; i <= 4; i++ {
		if _, cd, _ := code(t, func() error { _, err := verify(token2, email2, "passport", "RTNOPE999"); return err }()); cd != "referral_mismatch" {
			t.Fatalf("try %d: %s", i, cd)
		}
	}
	if status, cd, _ := code(t, func() error { _, err := verify(token2, email2, "passport", "RTNOPE999"); return err }()); status != 423 || cd != "referral_locked" {
		t.Fatalf("fifth wrong try: %d %s", status, cd)
	}
	if status, cd, _ := code(t, func() error { _, err := verify(token2, email2, "passport", nid2); return err }()); status != 423 || cd != "referral_locked" {
		t.Errorf("right answer after the lock: %d %s", status, cd)
	}

	// Creating again for the same ID revokes the old link and sends a new one (replaced).
	log.reset()
	res3, err := services.CreateReferral(ctx, instructor, models.CreateReferralRequest{IDType: "national_id", IDNumber: nid, Email: &email})
	if err != nil || !res3.Replaced || res3.ReferralID == res.ReferralID || res3.Notified.SMS {
		t.Fatalf("resend: %v %+v", err, res3)
	}
	token3 := tokenIn(t, log.emailTo(email)[0].body)
	if status, cd, _ := code(t, func() error { _, err := verify(token, email, "national_id", nid); return err }()); status != 404 || cd != "link_invalid" {
		t.Errorf("the replaced link: %d %s", status, cd)
	}
	if _, err := verify(token3, email, "national_id", nid); err != nil {
		t.Errorf("the new link: %v", err)
	}

	// Lists: masked contacts, never the ID number or the link; an instructor sees only their own.
	mine, err := services.ListReferrals(ctx, instructor, models.ReferralListRequest{})
	if err != nil || mine.Total != 2 || len(mine.Items) != 2 || mine.Items[0].ReferralID != res3.ReferralID {
		t.Fatalf("own list: %v %+v", err, mine)
	}
	for _, it := range mine.Items {
		if it.Status != "open" && it.Status != "revoked" {
			t.Errorf("status %s", it.Status)
		}
	}
	if it := mine.Items[0]; it.EmailMasked == nil || *it.EmailMasked != services.MaskEmail(email) || !strings.HasPrefix(*it.EmailMasked, "r***@") ||
		it.PhoneMasked != nil || it.IDType != "national_id" || it.IDTypeName != "National ID" || it.ReferrerUsrID != instructor {
		t.Errorf("own item: %+v", it)
	}
	if it := mine.Items[1]; it.PhoneMasked == nil || *it.PhoneMasked != services.MaskPhone(phoneE164) || !regexp.MustCompile(`^07\d\d\*\*\*\d{3}$`).MatchString(*it.PhoneMasked) {
		t.Errorf("phone masking: %+v", it)
	}
	rawList, _ := json.Marshal(mine)
	for _, secret := range []string{nid, strings.ToUpper(nid), email, phone, phoneE164, token, token3, stored} {
		if strings.Contains(string(rawList), secret) {
			t.Errorf("the list carries a secret value: %q", secret)
		}
	}
	all, err := services.ListReferrals(ctx, 0, models.ReferralListRequest{Q: email2})
	if err != nil || all.Total != 1 || all.Items[0].ReferralID != res2.ReferralID || all.Items[0].Status != "locked" {
		t.Errorf("staff search by exact email: %v %+v", err, all)
	}
	if all, _ := services.ListReferrals(ctx, 0, models.ReferralListRequest{Status: "locked"}); all == nil || all.Total < 1 {
		t.Error("status filter locked")
	}
	if _, err := services.ListReferrals(ctx, 0, models.ReferralListRequest{Status: "bogus"}); err == nil {
		t.Error("an unknown status was accepted")
	}
	if got, _ := services.ListReferrals(ctx, instructor, models.ReferralListRequest{Q: "RefTest Ann"}); got == nil || got.Total != 1 {
		t.Errorf("search by the referred first name: %+v", got)
	}

	// Revoke.
	revoked, err := services.RevokeReferral(ctx, res3.ReferralID, admin)
	if err != nil || revoked.Status != "revoked" {
		t.Fatalf("revoke: %v %+v", err, revoked)
	}
	if status, cd, _ := code(t, func() error { _, err := services.RevokeReferral(ctx, res3.ReferralID, admin); return err }()); status != 409 || cd != "referral_not_open" {
		t.Errorf("second revoke: %d %s", status, cd)
	}
	if status, cd, _ := code(t, func() error { _, err := services.RevokeReferral(ctx, 999999, admin); return err }()); status != 404 || cd != "referral_not_found" {
		t.Errorf("unknown revoke: %d %s", status, cd)
	}
	if status, cd, _ := code(t, func() error { _, err := verify(token3, email, "national_id", nid); return err }()); status != 404 || cd != "link_invalid" {
		t.Errorf("a revoked link: %d %s", status, cd)
	}

	// A failing channel does not fail the referral; it is reported.
	smsFails = true
	nid4, email4, phone4 := newPerson("C")
	res4, err := services.CreateReferral(ctx, admin, models.CreateReferralRequest{IDType: "alien_id", IDNumber: nid4, Email: &email4, Phone: &phone4})
	smsFails = false
	if err != nil || !res4.Notified.Email || res4.Notified.SMS {
		t.Errorf("sms down: %v %+v", err, res4)
	}

	// An instructor holds at most 20 open referrals (staff are not limited). The instructor has
	// 2 (one revoked, one replaced): count the open ones and fill up to 20.
	var open int
	conn.QueryRow(`SELECT count(*) FROM public.tbl_instructor_referral WHERE referrer_usr_id = $1 AND status = 'open' AND expires_at > LOCALTIMESTAMP`, instructor).Scan(&open)
	for i := open; i < 20; i++ {
		id := fmt.Sprintf("RTCAP%03d%s", i, digits)
		em := fmt.Sprintf("reftestcap%d%s@example.invalid", i, digits)
		if _, err := services.CreateReferral(ctx, instructor, models.CreateReferralRequest{IDType: "national_id", IDNumber: id, Email: &em}); err != nil {
			t.Fatalf("referral %d: %v", i, err)
		}
	}
	em := "reftestcapx" + digits + "@example.invalid"
	_, err = services.CreateReferral(ctx, instructor, models.CreateReferralRequest{IDType: "national_id", IDNumber: "RTCAPX" + digits, Email: &em})
	if status, cd, _ := code(t, err); status != 429 || cd != "referral_limit" {
		t.Errorf("21st open referral: %d %s", status, cd)
	}
	if _, err := services.CreateReferral(ctx, admin, models.CreateReferralRequest{IDType: "national_id", IDNumber: "RTCAPX" + digits, Email: &em}); err != nil {
		t.Errorf("staff are limited: %v", err)
	}
}

// The ID types and the documents are read from the lists at run time: an admin edit changes what is
// accepted without a code change.
func TestListsDriveReferralsAndApplications(t *testing.T) {
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	var baseline int64
	conn.QueryRow(`SELECT COALESCE(max(audit_id), 0) FROM public.tbl_audit_log`).Scan(&baseline)
	cleanupRef(conn, baseline)
	t.Cleanup(func() { cleanupRef(conn, baseline) })
	t.Setenv("JWT_SECRET_KEY", "ref-test-secret-ref-test-secret-0123")

	restore := services.SetNoticeSenderForTest(services.NoticeSender{})
	t.Cleanup(restore)
	var putKeys, removed []string
	oldPut, oldPresign, oldRemove := services.PutObjectFn, services.PresignObjectFn, services.RemoveObjectFn
	services.PutObjectFn = func(_ context.Context, key string, r io.Reader, size int64, _ string) error {
		io.Copy(io.Discard, r)
		putKeys = append(putKeys, key)
		return nil
	}
	services.RemoveObjectFn = func(_ context.Context, key string) error { removed = append(removed, key); return nil }
	t.Cleanup(func() {
		services.PutObjectFn, services.PresignObjectFn, services.RemoveObjectFn = oldPut, oldPresign, oldRemove
	})

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	digits := stamp[len(stamp)-9:]
	var adminID int
	if err := conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ('RefTestLists', 'A', $1, $1, 'admin') RETURNING usr_id`, "reftest-lists-"+digits).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = 'admin'`, adminID)
	actor := uint(adminID)
	school, err := services.ProposeSchool(ctx, actor, models.ProposeSchoolRequest{Name: "RefTest Lists " + digits, County: "047"})
	if err != nil {
		t.Fatal(err)
	}

	// The public read hides disabled values; the admin read shows them; the seeded rules are parsed from the list.
	docs, err := services.ApplicationDocumentTypes(ctx)
	if err != nil || len(docs) < 4 || docs[0].Code != "id_front" || !docs[0].Mandatory || !docs[3].ImageOnly || docs[3].MaxBytes != services.StorageMaxBytes {
		t.Fatalf("document types: %v %+v", err, docs)
	}

	// A new ID type with its own pattern.
	desc := "four digits"
	idv, err := services.CreateLOV(ctx, models.LOVTypeIdentificationDocuments, actor, models.CreateLOVRequest{Code: "rt_pin", Name: "Test pin", Description: &desc,
		Metadata: map[string]any{"pattern": "^[0-9]{4}$", "hint": "4 digits"}})
	if err != nil || idv.Code != "rt_pin" || !idv.Enabled || idv.Type != models.LOVTypeIdentificationDocuments {
		t.Fatalf("create ID type: %v %+v", err, idv)
	}
	if n, problem, err := services.ValidateIdentity(ctx, "rt_pin", " 12 34 "); err != nil || problem != nil || n != "1234" {
		t.Errorf("good pin: %q %v %v", n, problem, err)
	}
	if _, problem, _ := services.ValidateIdentity(ctx, "rt_pin", "12345"); problem == nil || problem.Field != "national_id_number" || !strings.Contains(problem.Message, "4 digits") {
		t.Errorf("bad pin: %+v", problem)
	}
	if _, problem, _ := services.ValidateIdentity(ctx, "no_such", "1234"); problem == nil || problem.Field != "id_type" {
		t.Errorf("unknown type: %+v", problem)
	}
	if n, problem, _ := services.ValidateIdentity(ctx, "passport", "ab 123456"); problem != nil || n != "AB123456" {
		t.Errorf("passport: %q %+v", n, problem)
	}
	if _, problem, _ := services.ValidateIdentity(ctx, "passport", "AB123"); problem == nil {
		t.Error("a 5 character passport was accepted (6 to 15 needed)")
	}
	email := "reftestpin" + digits + "@example.invalid"
	if _, err := services.CreateReferral(ctx, actor, models.CreateReferralRequest{IDType: "rt_pin", IDNumber: "1234", Email: &email}); err != nil {
		t.Errorf("referral with the new ID type: %v", err)
	}
	if _, err := services.UpdateLOV(ctx, models.LOVTypeIdentificationDocuments, idv.LovID, actor, models.UpdateLOVRequest{}); err == nil {
		t.Error("an empty update was accepted")
	} else if status, cd, _ := code(t, err); status != 422 || cd != "no_change" {
		t.Errorf("empty update: %d %s", status, cd)
	}
	off := false
	if v, err := services.UpdateLOV(ctx, models.LOVTypeIdentificationDocuments, idv.LovID, actor, models.UpdateLOVRequest{Enabled: &off}); err != nil || v.Enabled {
		t.Fatalf("disable: %v %+v", err, v)
	}
	if pub, _ := services.GetLOVs(ctx, models.LOVTypeIdentificationDocuments, false); strings.Contains(fmt.Sprint(pub), "rt_pin") {
		t.Error("the public list shows a disabled value")
	}
	if adm, _ := services.GetLOVs(ctx, models.LOVTypeIdentificationDocuments, true); !strings.Contains(fmt.Sprint(adm), "rt_pin") {
		t.Error("the admin list hides a disabled value")
	}
	_, err = services.CreateReferral(ctx, actor, models.CreateReferralRequest{IDType: "rt_pin", IDNumber: "1235", Email: &email})
	if status, _, data := code(t, err); status != 422 || data["fields"] == nil {
		t.Errorf("a disabled ID type was accepted: %v", err)
	}
	if _, err := services.CreateLOV(ctx, "nope", actor, models.CreateLOVRequest{Code: "rt_x", Name: "X", Metadata: map[string]any{}}); err == nil {
		t.Error("an unknown list was accepted")
	} else if status, cd, _ := code(t, err); status != 404 || cd != "lov_type_not_found" {
		t.Errorf("unknown list: %d %s", status, cd)
	}
	if _, err := services.CreateLOV(ctx, models.LOVTypeIdentificationDocuments, actor, models.CreateLOVRequest{Code: "rt_pin", Name: "Again", Metadata: map[string]any{"pattern": "^a$"}}); err == nil {
		t.Error("a duplicate code was accepted")
	} else if status, cd, _ := code(t, err); status != 409 || cd != "lov_exists" {
		t.Errorf("duplicate: %d %s", status, cd)
	}
	if _, err := services.CreateLOV(ctx, models.LOVTypeIdentificationDocuments, actor, models.CreateLOVRequest{Code: "rt_bad", Name: "Bad", Metadata: map[string]any{"pattern": "([a-z"}}); err == nil {
		t.Error("an invalid pattern was accepted")
	} else if status, cd, data := code(t, err); status != 422 || cd != "validation_failed" || data["fields"].([]services.InstructorFieldError)[0].Field != "metadata" {
		t.Errorf("invalid pattern: %d %s %v", status, cd, data)
	}

	// Staff entry with a passport: the ID is checked against the passport pattern.
	jpeg, pdf := jpegBytes, pdfBytes
	files := func() map[string]models.UploadFile {
		return map[string]models.UploadFile{
			"id_front": svcFile(jpeg, "front.jpg"), "id_back": svcFile(jpeg, "back.jpg"),
			"licence": svcFile(pdf, "licence.pdf"), "photo": svcFile(jpeg, "me.jpg"),
		}
	}
	form := models.ApplicationForm{FirstName: "RefTestPass", LastName: "Port", Email: "reftestpass" + digits + "@example.invalid", Phone: "07" + digits[:8],
		IDType: "passport", NationalIDNumber: "AB12", LicenceNumber: "RTL" + digits, SchoolID: school.School.SchoolID}
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: form, Files: files()}, actor)
	fields := instructorFields(t, err)
	if !fields["national_id_number"] || len(putKeys) != 0 {
		t.Errorf("a short passport: %v, %d stored", fields, len(putKeys))
	}
	form.NationalIDNumber = " ab 123456 "
	out, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: form, Files: files()}, actor)
	if err != nil || out.UsrID == 0 {
		t.Fatalf("passport staff entry: %v %+v", err, out)
	}
	app, _ := services.GetApplication(ctx, out.ApplicationID)
	if app == nil || app.IDType == nil || *app.IDType != "passport" || app.IDTypeName == nil || *app.IDTypeName != "Passport" || app.NationalID != "AB123456" {
		t.Errorf("stored application: %+v", app)
	}
	if ins, _ := services.GetInstructor(ctx, out.UsrID); ins == nil || ins.IDType == nil || *ins.IDType != "passport" || ins.NationalID != "AB123456" {
		t.Errorf("instructor: %+v", ins)
	}
	putKeys, removed = nil, nil

	// A new mandatory document is required at once; an optional one is not; the type's own rules apply.
	docV, err := services.CreateLOV(ctx, models.LOVTypeApplicationDocuments, actor, models.CreateLOVRequest{Code: "rt_doc", Name: "Test proof",
		Metadata: map[string]any{"mandatory": true, "image_only": false, "max_bytes": 1000, "formats": []string{"pdf"}}})
	if err != nil {
		t.Fatalf("create document type: %v", err)
	}
	next := form
	next.FirstName, next.NationalIDNumber, next.LicenceNumber = "RefTestNext", "AB654321", "RTL2"+digits
	next.Email, next.Phone = "reftestnext"+digits+"@example.invalid", "07"+digits[1:9]
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: next, Files: files()}, actor)
	if f := instructorFields(t, err); !f["rt_doc"] || len(f) != 1 || len(putKeys) != 0 {
		t.Errorf("the new mandatory document: %v, %d stored", f, len(putKeys))
	}
	withDoc := func(doc models.UploadFile) map[string]models.UploadFile {
		m := files()
		m["rt_doc"] = doc
		return m
	}
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: next, Files: withDoc(svcFile(jpeg, "proof.jpg"))}, actor)
	if se, ok := services.AsStorageError(err); !ok || se.Status != 415 || se.Data["field"] != "rt_doc" {
		t.Errorf("a JPEG for a PDF-only document: %v", err)
	}
	if len(putKeys) != len(removed) || len(putKeys) == 0 {
		t.Errorf("stored %d removed %d after the refused document", len(putKeys), len(removed))
	}
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: next, Files: withDoc(svcFile(bytes.Repeat(pdf, 100), "big.pdf"))}, actor)
	if se, ok := services.AsStorageError(err); !ok || se.Status != 413 || !strings.Contains(se.Message, "KB") {
		t.Errorf("over the document's size: %v", err)
	}
	out2, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: next, Files: withDoc(svcFile(pdf, "proof.pdf"))}, actor)
	if err != nil {
		t.Fatalf("with the new document: %v", err)
	}
	app2, _ := services.GetApplication(ctx, out2.ApplicationID)
	hasKind := false
	for _, f := range app2.Files {
		hasKind = hasKind || f.Kind == "rt_doc"
	}
	if !hasKind || len(app2.Files) != 5 {
		t.Errorf("files of the application: %+v", app2.Files)
	}
	// Optional: left out is fine.
	if _, err := services.UpdateLOV(ctx, models.LOVTypeApplicationDocuments, docV.LovID, actor, models.UpdateLOVRequest{
		Metadata: map[string]any{"mandatory": false, "image_only": false, "max_bytes": 1000, "formats": []string{"pdf"}}}); err != nil {
		t.Fatal(err)
	}
	third := next
	third.FirstName, third.NationalIDNumber, third.LicenceNumber = "RefTestThird", "AB777777", "RTL3"+digits
	third.Email, third.Phone = "reftestthird"+digits+"@example.invalid", "07"+digits[2:9]+"1"
	if _, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: third, Files: files()}, actor); err != nil {
		t.Errorf("an optional document left out: %v", err)
	}
}
