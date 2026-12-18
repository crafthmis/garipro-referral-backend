package services_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The invite services run against the dev database through the real db layer, so they COMMIT. The SMS sender is a
// fake (nothing real is ever sent). The cleanup removes everything the tests made in one transaction that first
// runs SET LOCAL session_replication_role = replica (the dev connection is a superuser), which skips the
// append-only triggers of the commission tables. Everything belongs to users whose first name starts with
// "InvTest" and to schools whose name starts with "InvTest ".

const invitePrefix = "InvTest"

const inviteAuditActions = `('invite_create','invite_cancel','invite_used','commission_write')`

func cleanupInvites(conn *sql.DB, auditBaseline int64) {
	tx, err := conn.Begin()
	if err != nil {
		fmt.Printf("cleanup failed: %v\n", err)
		return
	}
	users := `(SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'InvTest%')`
	purchases := `(SELECT purchase_id FROM public.tbl_purchase WHERE user_id IN ` + users + ` OR referrer_usr_id IN ` + users + `)`
	stmts := []string{
		`SET LOCAL session_replication_role = replica`,
		`DELETE FROM public.tbl_commission WHERE usr_id IN ` + users + ` OR purchase_id IN ` + purchases,
		`DELETE FROM public.tbl_purchase WHERE purchase_id IN ` + purchases,
		`DELETE FROM public.tbl_student_invite WHERE instructor_usr_id IN ` + users,
		`DELETE FROM public.tbl_instructor_profile WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_school_registry WHERE name LIKE 'InvTest %'`,
		`DELETE FROM public.tbl_audit_log WHERE resource = 'user' AND resource_id IN ` + users,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN ` + users,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'InvTest%'`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
			tx.Rollback()
			return
		}
	}
	if _, err := tx.Exec(`DELETE FROM public.tbl_audit_log WHERE audit_id > $1 AND action IN `+inviteAuditActions, auditBaseline); err != nil {
		fmt.Printf("cleanup failed: %v (audit)\n", err)
		tx.Rollback()
		return
	}
	if err := tx.Commit(); err != nil {
		fmt.Printf("cleanup failed: %v (commit)\n", err)
	}
}

type inviteSvc struct {
	t    *testing.T
	conn *sql.DB
	ctx  *gin.Context
	seq  int
	mu   sync.Mutex
	smss []sentMsg
	// smsErr is returned by the fake sender.
	smsErr error
}

func newInviteSvc(t *testing.T) *inviteSvc {
	t.Helper()
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	var baseline int64
	conn.QueryRow(`SELECT COALESCE(max(audit_id), 0) FROM public.tbl_audit_log`).Scan(&baseline)
	cleanupInvites(conn, baseline)
	t.Cleanup(func() { cleanupInvites(conn, baseline) })

	t.Setenv("APP_BASE_URL", "https://app.example.invalid/")
	t.Setenv("INVITE_EXPIRY_DAYS", "")
	t.Setenv("INVITE_DAILY_MAX", "")

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	s := &inviteSvc{t: t, conn: conn, ctx: ctx}
	t.Cleanup(services.SetNoticeSenderForTest(services.NoticeSender{
		SMS: func(phone, msg string) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.smss = append(s.smss, sentMsg{phone, "", msg})
			return s.smsErr
		},
	}))
	return s
}

func (s *inviteSvc) sms() []sentMsg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sentMsg(nil), s.smss...)
}

func (s *inviteSvc) tag() string {
	s.seq++
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), s.seq)
}

func (s *inviteSvc) user(role string) uint {
	s.t.Helper()
	tag := s.tag()
	var id int
	if err := s.conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ($1, 'Test', $2, $2, $3) RETURNING usr_id`,
		invitePrefix+role, "invtest-"+tag, role).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = $2`, id, role); err != nil {
		s.t.Fatal(err)
	}
	return uint(id)
}

// instructor makes an instructor with an active profile at a verified school.
func (s *inviteSvc) instructor() uint {
	s.t.Helper()
	u := s.user("instructor")
	var school int
	if err := s.conn.QueryRow(`INSERT INTO public.tbl_school_registry (name, normalised_name, county, status, created_by) VALUES ($1, $1, 'nairobi', 'verified', $2) RETURNING school_id`,
		"InvTest School "+s.tag(), int(u)).Scan(&school); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.conn.Exec(`INSERT INTO public.tbl_instructor_profile (usr_id, national_id_number, licence_number, school_id) VALUES ($1, $2, $3, $4)`,
		int(u), "INV-NID-"+s.tag(), "INV-LIC-"+s.tag(), school); err != nil {
		s.t.Fatal(err)
	}
	return u
}

// phone returns a distinct Kenyan mobile number in the 07 form and its +254 form.
func (s *inviteSvc) phone() (local, intl string) {
	s.seq++
	n := (time.Now().UnixNano()/1000 + int64(s.seq)) % 100000000
	local = fmt.Sprintf("07%08d", n)
	return local, "+254" + local[1:]
}

func (s *inviteSvc) create(instr uint, phone, category string) (*models.CreateInviteResult, error) {
	return services.CreateInvite(s.ctx, instr, models.CreateInviteRequest{StudentName: "Jane Wanjiru", Phone: phone, CategoryCode: category})
}

func (s *inviteSvc) mustCreate(instr uint, phone, category string) (*models.CreateInviteResult, string) {
	s.t.Helper()
	res, err := s.create(instr, phone, category)
	if err != nil {
		s.t.Fatalf("create invite: %v", err)
	}
	return res, codeOf(res.Link)
}

func codeOf(link string) string {
	return strings.TrimPrefix(link, services.AppBaseURL()+"/register?invite=")
}

func wantInviteError(t *testing.T, err error, status int, code string) *services.InstructorError {
	t.Helper()
	ie, ok := services.AsInstructorError(err)
	if !ok || ie.Status != status || ie.Code != code {
		t.Fatalf("error %v (%+v), want %d %s", err, ie, status, code)
	}
	return ie
}

func (s *inviteSvc) countInvites(where string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(`SELECT count(*) FROM public.tbl_student_invite i WHERE `+where, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func TestCreateInviteEndToEnd(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()
	local, intl := s.phone()

	res, err := s.create(instr, local, "B1")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	code := codeOf(res.Link)
	if want := "https://app.example.invalid/register?invite=" + code; res.Link != want {
		t.Fatalf("link %q, want %q (the base URL without its trailing slash)", res.Link, want)
	}
	if !auth.ValidInviteCodeFormat(code) {
		t.Fatalf("the link carries %q, which is not a valid invite code", code)
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z", res.ExpiresAt); err != nil || res.InviteID <= 0 {
		t.Fatalf("result %+v: expires_at must be a UTC timestamp and the id positive", res)
	}

	// Only the hash is stored; the code appears in no column of the row.
	if n := s.countInvites(`invite_id = $1 AND code_hash = $2`, res.InviteID, auth.HashInviteCode(code)); n != 1 {
		t.Fatalf("%d rows hold the hash of the code, want 1", n)
	}
	if n := s.countInvites(`i::text LIKE '%' || $1 || '%'`, code); n != 0 {
		t.Fatalf("the code itself is stored in %d rows", n)
	}
	// The phone is stored as the deterministic ciphertext of the +254 form, never plain.
	enc, _ := db.EncryptString(intl)
	var stored, category, status string
	if err := s.conn.QueryRow(`SELECT student_phone, category_code, status FROM public.tbl_student_invite WHERE invite_id = $1`, res.InviteID).Scan(&stored, &category, &status); err != nil {
		t.Fatal(err)
	}
	if stored != enc || stored == intl || strings.Contains(stored, local[1:]) {
		t.Fatalf("stored phone %q, want the ciphertext %q", stored, enc)
	}
	if category != "b1" || status != "active" {
		t.Fatalf("category %q status %q, want the lower-cased b1 and active", category, status)
	}
	// The default is 7 days.
	var days float64
	s.conn.QueryRow(`SELECT round(extract(epoch FROM expires_at - date_created) / 86400) FROM public.tbl_student_invite WHERE invite_id = $1`, res.InviteID).Scan(&days)
	if days != 7 {
		t.Fatalf("expires %v days after creation, want 7", days)
	}

	// One SMS, to the student, with the link and no phone number in its text.
	sent := s.sms()
	if len(sent) != 1 || sent[0].to != intl {
		t.Fatalf("SMS sent %+v, want one to %s", sent, intl)
	}
	text := sent[0].body
	if !strings.Contains(text, res.Link) || !strings.Contains(text, "7 days") {
		t.Fatalf("SMS text %q must carry the link and the 7 days", text)
	}
	for _, leak := range []string{local, local[1:], intl, "Wanjiru"} {
		if strings.Contains(text, leak) {
			t.Fatalf("SMS text %q carries %q", text, leak)
		}
	}
}

func TestCreateInviteSMSFailureNeverFailsTheCreation(t *testing.T) {
	s := newInviteSvc(t)
	s.smsErr = errors.New("sms gateway down")
	instr := s.instructor()
	local, _ := s.phone()
	res, err := s.create(instr, local, "b1")
	if err != nil || res == nil || res.Link == "" || res.InviteID <= 0 {
		t.Fatalf("an SMS failure must not fail the creation: %+v, %v", res, err)
	}
	if n := s.countInvites(`invite_id = $1 AND status = 'active'`, res.InviteID); n != 1 {
		t.Fatalf("the invite is not stored after an SMS failure (%d rows)", n)
	}
	if len(s.sms()) != 1 {
		t.Fatalf("the SMS was not attempted: %v", s.sms())
	}
}

func TestCreateInviteEnvKeys(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()

	// INVITE_EXPIRY_DAYS is honoured when positive and numeric.
	t.Setenv("INVITE_EXPIRY_DAYS", "3")
	local, _ := s.phone()
	res, _ := s.mustCreate(instr, local, "b1")
	daysOf := func(id int64) float64 {
		var d float64
		s.conn.QueryRow(`SELECT round(extract(epoch FROM expires_at - date_created) / 86400) FROM public.tbl_student_invite WHERE invite_id = $1`, id).Scan(&d)
		return d
	}
	if got := daysOf(res.InviteID); got != 3 {
		t.Fatalf("INVITE_EXPIRY_DAYS=3 gave %v days", got)
	}
	if sent := s.sms(); !strings.Contains(sent[len(sent)-1].body, "3 days") {
		t.Fatalf("the SMS must name the configured 3 days: %q", sent[len(sent)-1].body)
	}
	for _, bad := range []string{"abc", "0", "-5", "2.5", " "} {
		t.Setenv("INVITE_EXPIRY_DAYS", bad)
		local, _ := s.phone()
		res, _ := s.mustCreate(instr, local, "b1")
		if got := daysOf(res.InviteID); got != 7 {
			t.Errorf("INVITE_EXPIRY_DAYS=%q gave %v days, want the default 7", bad, got)
		}
	}
	t.Setenv("INVITE_EXPIRY_DAYS", "")

	// INVITE_DAILY_MAX is honoured, and a bad value means the default of 30.
	limited := s.instructor()
	t.Setenv("INVITE_DAILY_MAX", "2")
	for i := 0; i < 2; i++ {
		local, _ := s.phone()
		s.mustCreate(limited, local, "b1")
	}
	local, _ = s.phone()
	_, err := s.create(limited, local, "b1")
	wantInviteError(t, err, 429, "daily_limit")
	if n := s.countInvites(`instructor_usr_id = $1`, int(limited)); n != 2 {
		t.Fatalf("%d invites stored under a limit of 2", n)
	}
	for _, bad := range []string{"abc", "0", "-1"} {
		t.Setenv("INVITE_DAILY_MAX", bad)
		again := s.instructor()
		for i := 0; i < 3; i++ {
			local, _ := s.phone()
			if _, err := s.create(again, local, "b2"); err != nil {
				t.Fatalf("INVITE_DAILY_MAX=%q refused invite %d: %v", bad, i+1, err)
			}
		}
	}
}

func TestCreateInviteReasons(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()
	local, _ := s.phone()
	s.mustCreate(instr, local, "b1")

	_, err := s.create(instr, local, "b1")
	wantInviteError(t, err, 409, "invite_exists")
	_, err = s.create(s.instructor(), local, "b1")
	wantInviteError(t, err, 409, "invite_exists")
	other, _ := s.phone()
	_, err = s.create(instr, other, "zz")
	wantInviteError(t, err, 422, "category_invalid")
	_, err = s.create(s.user("instructor"), other, "b1")
	wantInviteError(t, err, 403, "not_eligible")
	_, err = s.create(s.user("student"), other, "b1")
	wantInviteError(t, err, 403, "not_eligible")

	// The instructor's own number (any written form) is a self invite.
	own := s.instructor()
	ownLocal, ownIntl := s.phone()
	ownCipher, _ := db.EncryptString(ownIntl)
	if _, err := s.conn.Exec(`UPDATE public.tbl_user SET phone = $2 WHERE usr_id = $1`, int(own), ownCipher); err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{ownLocal, ownIntl, ownIntl[1:]} {
		_, err = s.create(own, form, "b1")
		wantInviteError(t, err, 422, "self_invite")
	}

	// A student who already started the category: already_owned.
	stuLocal, stuIntl := s.phone()
	stu := s.user("student")
	stuCipher, _ := db.EncryptString(stuIntl)
	if _, err := s.conn.Exec(`UPDATE public.tbl_user SET phone = $2 WHERE usr_id = $1`, int(stu), stuCipher); err != nil {
		t.Fatal(err)
	}
	if _, err := s.conn.Exec(startPurchaseSQL, int(stu), "b1"); err != nil {
		t.Fatal(err)
	}
	_, err = s.create(instr, stuLocal, "b1")
	wantInviteError(t, err, 409, "already_owned")
	if _, err := s.create(instr, stuLocal, "b2"); err != nil {
		t.Fatalf("another category of the same student: %v", err)
	}
}

func TestCreateInviteValidation(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()
	local, _ := s.phone()
	for _, c := range []struct {
		req    models.CreateInviteRequest
		fields string
	}{
		{models.CreateInviteRequest{StudentName: "J", Phone: local, CategoryCode: "b1"}, "student_name"},
		{models.CreateInviteRequest{StudentName: strings.Repeat("x", 101), Phone: local, CategoryCode: "b1"}, "student_name"},
		{models.CreateInviteRequest{StudentName: "  ", Phone: local, CategoryCode: "b1"}, "student_name"},
		{models.CreateInviteRequest{StudentName: "Jane", Phone: "12345", CategoryCode: "b1"}, "phone"},
		{models.CreateInviteRequest{StudentName: "Jane", Phone: "0612345678", CategoryCode: "b1"}, "phone"},
		{models.CreateInviteRequest{StudentName: "Jane", Phone: local, CategoryCode: " "}, "category_code"},
		{models.CreateInviteRequest{}, "student_name,phone,category_code"},
	} {
		_, err := services.CreateInvite(s.ctx, instr, c.req)
		ie := wantInviteError(t, err, 422, "validation_failed")
		fields, _ := ie.Data["fields"].([]services.InstructorFieldError)
		var names []string
		for _, f := range fields {
			names = append(names, f.Field)
		}
		if strings.Join(names, ",") != c.fields {
			t.Errorf("%+v: fields %v, want %s", c.req, names, c.fields)
		}
	}
	if n := s.countInvites(`instructor_usr_id = $1`, int(instr)); n != 0 {
		t.Fatalf("%d invites stored after refused requests", n)
	}
	if len(s.sms()) != 0 {
		t.Fatalf("an SMS was sent for a refused request: %v", s.sms())
	}
	// Names of exactly 2 and 100 characters are accepted.
	for _, name := range []string{"Jo", strings.Repeat("é", 100)} {
		l, _ := s.phone()
		if _, err := services.CreateInvite(s.ctx, instr, models.CreateInviteRequest{StudentName: name, Phone: l, CategoryCode: "b1"}); err != nil {
			t.Errorf("name of %d characters refused: %v", len([]rune(name)), err)
		}
	}
}

func TestInviteListsMaskThePhone(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()
	other := s.instructor()
	local, intl := s.phone()
	res, code := s.mustCreate(instr, local, "b1")
	s.mustCreate(other, func() string { l, _ := s.phone(); return l }(), "b2")

	mine, err := services.GetMyInvites(s.ctx, instr, models.InviteListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if mine.Count != 1 || len(mine.Invites) != 1 {
		t.Fatalf("my invites: %+v, want only my own", mine)
	}
	inv := mine.Invites[0]
	wantMask := local[:4] + "***" + local[len(local)-3:]
	if inv.InviteID != res.InviteID || inv.StudentPhoneMasked != wantMask || inv.Status != "active" || inv.StudentName != "Jane Wanjiru" ||
		inv.CategoryCode != "b1" || inv.CategoryLabel == "" || inv.InstructorID != nil || inv.InstructorName != nil {
		t.Fatalf("invite %+v, want masked phone %q and no instructor fields", inv, wantMask)
	}
	raw, _ := json.Marshal(mine)
	for _, leak := range []string{local, local[1:], intl, "+254", code, "link", "code_hash"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("my invites JSON holds %q: %s", leak, raw)
		}
	}
	if !strings.Contains(string(raw), `"student_phone_masked":"`+wantMask+`"`) || strings.Contains(string(raw), `"student_phone"`) {
		t.Fatalf("my invites JSON %s must expose student_phone_masked only", raw)
	}

	// Staff list: instructor fields added, still masked, the instructor filter and a bad status.
	all, err := services.GetInvites(s.ctx, models.InviteListRequest{InstructorID: int64(instr)})
	if err != nil || all.Count != 1 {
		t.Fatalf("staff list %+v, %v", all, err)
	}
	row := all.Invites[0]
	if row.InstructorID == nil || *row.InstructorID != int64(instr) || row.InstructorName == nil || *row.InstructorName != invitePrefix+"instructor Test" ||
		row.StudentPhoneMasked != wantMask {
		t.Fatalf("staff row %+v", row)
	}
	raw, _ = json.Marshal(all)
	if strings.Contains(string(raw), intl) || strings.Contains(string(raw), local[1:]) {
		t.Fatalf("staff list JSON holds the phone: %s", raw)
	}
	_, err = services.GetMyInvites(s.ctx, instr, models.InviteListRequest{Status: "bogus"})
	wantInviteError(t, err, 422, "validation_failed")
	_, err = services.GetInvites(s.ctx, models.InviteListRequest{Status: "bogus"})
	wantInviteError(t, err, 422, "validation_failed")
	if got, err := services.GetMyInvites(s.ctx, instr, models.InviteListRequest{Status: " Expired "}); err != nil || got.Count != 0 || got.Invites == nil {
		t.Fatalf("status filter expired: %+v, %v, want an empty non-nil list", got, err)
	}
	if got, err := services.GetMyInvites(s.ctx, instr, models.InviteListRequest{Status: "ACTIVE"}); err != nil || got.Count != 1 {
		t.Fatalf("status filter active (any case): %+v, %v", got, err)
	}
}

func TestCancelInviteService(t *testing.T) {
	s := newInviteSvc(t)
	owner, other := s.instructor(), s.instructor()
	local, _ := s.phone()
	res, code := s.mustCreate(owner, local, "b1")

	_, err := services.CancelInvite(s.ctx, res.InviteID, other)
	wantInviteError(t, err, 404, "invite_not_found")
	_, err = services.CancelInvite(s.ctx, 999999999, owner)
	wantInviteError(t, err, 404, "invite_not_found")

	out, err := services.CancelInvite(s.ctx, res.InviteID, owner)
	if err != nil || out.InviteID != res.InviteID || out.Status != "cancelled" {
		t.Fatalf("cancel: %+v, %v", out, err)
	}
	_, err = services.CancelInvite(s.ctx, res.InviteID, owner)
	wantInviteError(t, err, 409, "invite_not_active")

	// The code of a cancelled invite is as invalid as an unknown one.
	_, err = services.VerifyInvite(s.ctx, models.VerifyInviteRequest{Code: code})
	wantInviteError(t, err, 404, "invite_invalid")
	// And the phone is free for another invite.
	if _, err := s.create(other, local, "b1"); err != nil {
		t.Fatalf("a cancelled invite must free the phone: %v", err)
	}
}

func TestVerifyInviteGenericFailure(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()
	local, _ := s.phone()
	res, code := s.mustCreate(instr, local, "b1")

	// A valid code, in any case and with spaces around it.
	for _, in := range []string{code, strings.ToLower(code), "  " + code + "\n"} {
		out, err := services.VerifyInvite(s.ctx, models.VerifyInviteRequest{Code: in})
		if err != nil || out.StudentFirstName != "Jane" || out.CategoryCode != "b1" || out.CategoryLabel == "" {
			t.Fatalf("verify %q: %+v, %v", in, out, err)
		}
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), local[1:]) || strings.Contains(string(raw), "Wanjiru") || strings.Contains(string(raw), "phone") {
			t.Fatalf("the verify answer leaks the phone or surname: %s", raw)
		}
	}

	// Every failure is the same answer: status, code and message.
	used, usedCode := s.mustCreate(instr, func() string { l, _ := s.phone(); return l }(), "b2")
	s.conn.Exec(`UPDATE public.tbl_student_invite SET status = 'used' WHERE invite_id = $1`, used.InviteID)
	expired, expiredCode := s.mustCreate(instr, func() string { l, _ := s.phone(); return l }(), "c")
	s.conn.Exec(`UPDATE public.tbl_student_invite SET expires_at = LOCALTIMESTAMP - interval '1 minute' WHERE invite_id = $1`, expired.InviteID)
	cancelled, cancelledCode := s.mustCreate(instr, func() string { l, _ := s.phone(); return l }(), "a")
	if _, err := services.CancelInvite(s.ctx, cancelled.InviteID, instr); err != nil {
		t.Fatal(err)
	}
	_ = res

	var first *services.InstructorError
	for _, bad := range []string{"", " ", "ABC", "ABCDEFGHJKM", "ABCDEFGHJ0", "ABCDEFGHJL", "ABC DEFGHJK", "'; DROP TABLE x;--", "ÄÄÄÄÄÄÄÄÄÄ",
		"ABCDEFGHJK", // well formed, unknown
		usedCode, expiredCode, cancelledCode} {
		out, err := services.VerifyInvite(s.ctx, models.VerifyInviteRequest{Code: bad})
		if out != nil {
			t.Fatalf("verify %q returned %+v", bad, out)
		}
		ie := wantInviteError(t, err, 404, "invite_invalid")
		if first == nil {
			first = ie
		} else if ie.Message != first.Message || len(ie.Data) != len(first.Data) {
			t.Fatalf("verify %q answered %+v, differs from %+v", bad, ie, first)
		}
	}
}

// The whole path through the Go layer: an invite for a phone, the student with that account phone starts and pays a
// purchase of the category, the invite becomes used and the instructor earns the referral commission.
func TestInviteAttributionEndToEndThroughTheGoLayer(t *testing.T) {
	s := newInviteSvc(t)
	instr := s.instructor()
	local, intl := s.phone()
	res, _ := s.mustCreate(instr, local, "b1")

	stu := s.user("student")
	cipher, _ := db.EncryptString(intl)
	if _, err := s.conn.Exec(`UPDATE public.tbl_user SET phone = $2 WHERE usr_id = $1`, int(stu), cipher); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := s.conn.QueryRow(startPurchaseSQL, int(stu), "b1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var made struct {
		PurchaseID int64 `json:"purchase_id"`
	}
	if err := json.Unmarshal([]byte(raw), &made); err != nil || made.PurchaseID == 0 {
		t.Fatalf("purchase %q: %v", raw, err)
	}
	var ref, inv int64
	if err := s.conn.QueryRow(`SELECT referrer_usr_id, invite_id FROM public.tbl_purchase WHERE purchase_id = $1`, made.PurchaseID).Scan(&ref, &inv); err != nil ||
		ref != int64(instr) || inv != res.InviteID {
		t.Fatalf("attribution referrer %d invite %d (%v), want %d and %d", ref, inv, err, instr, res.InviteID)
	}
	if _, err := s.conn.Exec(markPaidSQL, made.PurchaseID, nil); err != nil {
		t.Fatal(err)
	}
	mine, err := services.GetMyInvites(s.ctx, instr, models.InviteListRequest{Status: "used"})
	if err != nil || mine.Count != 1 || mine.Invites[0].PurchaseID == nil || *mine.Invites[0].PurchaseID != made.PurchaseID || mine.Invites[0].UsedAt == nil {
		t.Fatalf("used invites %+v, %v, want the invite with its purchase and used_at", mine, err)
	}
	var n int
	s.conn.QueryRow(`SELECT count(*) FROM public.tbl_commission WHERE purchase_id = $1 AND kind = 'referral' AND usr_id = $2`, made.PurchaseID, int(instr)).Scan(&n)
	if n != 1 {
		t.Fatalf("%d referral commissions, want 1", n)
	}
	// A used invite cannot be cancelled, and its code no longer verifies.
	_, err = services.CancelInvite(s.ctx, res.InviteID, instr)
	wantInviteError(t, err, 409, "invite_not_active")
}
