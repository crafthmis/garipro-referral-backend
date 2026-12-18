package services_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"referral.garipro.com/auth"
	"referral.garipro.com/tests/testutil"
)

// The invite procedures and functions run on the dev database inside a rolled-back transaction. The student
// phone is opaque text to the database (the Go layer encrypts it), so these tests use plain placeholder strings
// and give the student accounts the same string as their phone, which is what the attribution compares.

const (
	inviteCreateSQL = `CALL public.spo_invite_create($1::integer, $2::text, $3::text, $4::text, $5::text, $6::integer, $7::integer, NULL)`
	inviteCancelSQL = `CALL public.spo_invite_cancel($1::bigint, $2::integer, NULL)`
	inviteVerifySQL = `SELECT public.fnc_invite_verify($1::text)::text`
	myInvitesSQL    = `SELECT public.fnc_get_my_invites($1::integer, $2::text, $3::integer, $4::integer)::text`
	allInvitesSQL   = `SELECT public.fnc_get_invites($1::text, $2::integer, $3::integer, $4::integer)::text`
)

var inviteSeq int64

type inviteEnv struct {
	t *testing.T
	f *testutil.Tx
}

func newInviteEnv(t *testing.T) *inviteEnv {
	t.Helper()
	return &inviteEnv{t: t, f: testutil.NewTx(t)}
}

func (e *inviteEnv) tag() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), atomic.AddInt64(&inviteSeq, 1))
}

func (e *inviteEnv) phone() string { return "INVPH-" + e.tag() }

func (e *inviteEnv) school(status string) int {
	e.t.Helper()
	owner := e.f.NewUser("admin", "inv-owner-"+e.tag(), true)
	return e.f.IntRow(`INSERT INTO public.tbl_school_registry (name, normalised_name, county, status, created_by)
		VALUES ($1, $1, 'nairobi', $2, $3) RETURNING school_id`, "InvTest "+e.tag(), status, owner)
}

// instructorAt makes an instructor with a profile of the given status at a school of the given status.
func (e *inviteEnv) instructorAt(schoolStatus, profileStatus string) (usr, school int) {
	e.t.Helper()
	school = e.school(schoolStatus)
	usr = e.f.NewUser("instructor", "inv-ins-"+e.tag(), true)
	e.f.Exec(`INSERT INTO public.tbl_instructor_profile (usr_id, national_id_number, licence_number, school_id, status)
		VALUES ($1, $2, $3, $4, $5)`, usr, "NID-"+e.tag(), "LIC-"+e.tag(), school, profileStatus)
	return usr, school
}

func (e *inviteEnv) instructor() (usr, school int) { return e.instructorAt("verified", "active") }

func (e *inviteEnv) student(phone string) int {
	e.t.Helper()
	id := e.f.NewUser("student", "inv-stu-"+e.tag(), true)
	e.f.Exec(`UPDATE public.tbl_user SET phone = $2 WHERE usr_id = $1`, id, phone)
	return id
}

func (e *inviteEnv) hashOf(code string) string { return auth.HashInviteCode(code) }

func (e *inviteEnv) answer(query string, args ...any) map[string]any {
	e.t.Helper()
	raw := e.f.StrRow(query, args...)
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		e.t.Fatalf("answer %q of %s: %v", raw, query, err)
	}
	return m
}

// createWith calls spo_invite_create with a fresh code hash and returns the answer and the hash used.
func (e *inviteEnv) createWith(instr int, phone, category string, days, max int) (map[string]any, string) {
	e.t.Helper()
	hash := e.hashOf("CODE" + e.tag())
	return e.answer(inviteCreateSQL, instr, "Jane Wanjiru", phone, category, hash, days, max), hash
}

func (e *inviteEnv) create(instr int, phone, category string) (map[string]any, string) {
	return e.createWith(instr, phone, category, 7, 30)
}

// mustCreate creates an invite that must succeed and returns its id and hash.
func (e *inviteEnv) mustCreate(instr int, phone, category string) (int64, string) {
	e.t.Helper()
	m, hash := e.create(instr, phone, category)
	if m["ok"] != true {
		e.t.Fatalf("create invite for %s %s: %v", phone, category, m)
	}
	return int64(m["invite_id"].(float64)), hash
}

func (e *inviteEnv) wantReason(m map[string]any, reason string) {
	e.t.Helper()
	if m["ok"] != false || m["reason"] != reason {
		e.t.Fatalf("answer %v, want ok false with reason %q", m, reason)
	}
	if _, has := m["invite_id"]; has {
		e.t.Fatalf("a refused create returned an invite id: %v", m)
	}
}

func (e *inviteEnv) status(id int64) string {
	e.t.Helper()
	return e.f.StrRow(`SELECT status FROM public.tbl_student_invite WHERE invite_id = $1`, id)
}

func (e *inviteEnv) rows(where string, args ...any) int {
	e.t.Helper()
	return e.f.IntRow(`SELECT count(*) FROM public.tbl_student_invite WHERE `+where, args...)
}

func (e *inviteEnv) expire(id int64) {
	e.t.Helper()
	e.f.Exec(`UPDATE public.tbl_student_invite SET expires_at = LOCALTIMESTAMP - interval '1 minute' WHERE invite_id = $1`, id)
}

type inviteJSON struct {
	InviteID       int64   `json:"invite_id"`
	InstructorID   *int64  `json:"instructor_id"`
	InstructorName *string `json:"instructor_name"`
	StudentName    string  `json:"student_name"`
	StudentPhone   string  `json:"student_phone"`
	CategoryCode   string  `json:"category_code"`
	CategoryLabel  string  `json:"category_label"`
	Status         string  `json:"status"`
	ExpiresAt      string  `json:"expires_at"`
	UsedAt         *string `json:"used_at"`
	PurchaseID     *int64  `json:"purchase_id"`
	DateCreated    string  `json:"date_created"`
}

func (e *inviteEnv) list(query string, args ...any) []inviteJSON {
	e.t.Helper()
	var out []inviteJSON
	raw := e.f.StrRow(query, args...)
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		e.t.Fatalf("list %q: %v", raw, err)
	}
	return out
}

func inviteIDs(list []inviteJSON) []int64 {
	out := make([]int64, 0, len(list))
	for _, i := range list {
		out = append(out, i.InviteID)
	}
	return out
}

func TestInviteCreateSuccess(t *testing.T) {
	e := newInviteEnv(t)
	instr, school := e.instructor()
	phone := e.phone()

	m, hash := e.create(instr, phone, "b1")
	if m["ok"] != true || m["invite_id"] == nil {
		t.Fatalf("create: %v", m)
	}
	id := int64(m["invite_id"].(float64))
	expires, _ := m["expires_at"].(string)
	if _, err := time.Parse("2006-01-02T15:04:05Z", expires); err != nil {
		t.Fatalf("expires_at %q is not a UTC timestamp: %v", expires, err)
	}
	if !e.f.BoolRow(`SELECT code_hash = $2 AND instructor_usr_id = $3 AND school_id = $4 AND student_name = 'Jane Wanjiru'
		AND student_phone = $5 AND category_code = 'b1' AND status = 'active' AND used_at IS NULL AND purchase_id IS NULL
		AND cancelled_at IS NULL AND expires_at = LOCALTIMESTAMP + interval '7 days'
		FROM public.tbl_student_invite WHERE invite_id = $1`, id, hash, instr, school, phone) {
		t.Fatal("the stored invite does not match what was created (hash, instructor, school at creation, phone, 7 days)")
	}
	if !e.f.BoolRow(`SELECT date_created IS NOT NULL AND last_updated IS NOT NULL FROM public.tbl_student_invite WHERE invite_id = $1`, id) {
		t.Fatal("audit timestamps missing")
	}

	// The name is trimmed; the expiry follows p_expiry_days and a non-positive value falls back to 7.
	hash2 := e.hashOf("CODE" + e.tag())
	m = e.answer(inviteCreateSQL, instr, "  Peter Otieno  ", e.phone(), "b2", hash2, 3, 30)
	if m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
	pid := int64(m["invite_id"].(float64))
	if !e.f.BoolRow(`SELECT student_name = 'Peter Otieno' AND expires_at = LOCALTIMESTAMP + interval '3 days' FROM public.tbl_student_invite WHERE invite_id = $1`, pid) {
		t.Fatal("a trimmed name and a 3 day expiry were expected")
	}
	for _, days := range []int{0, -4} {
		m, _ = e.createWith(instr, e.phone(), "c", days, 30)
		if m["ok"] != true {
			t.Fatalf("create: %v", m)
		}
		did := int64(m["invite_id"].(float64))
		if !e.f.BoolRow(`SELECT expires_at = LOCALTIMESTAMP + interval '7 days' FROM public.tbl_student_invite WHERE invite_id = $1`, did) {
			t.Fatalf("p_expiry_days %d must fall back to 7 days", days)
		}
	}
}

func TestInviteCreateNotEligible(t *testing.T) {
	e := newInviteEnv(t)
	cases := map[string]int{}
	cases["unverified school"], _ = e.instructorAt("unverified", "active")
	cases["suspended profile"], _ = e.instructorAt("verified", "suspended")
	cases["no profile"] = e.f.NewUser("instructor", "inv-noprof-"+e.tag(), true)
	cases["unknown user"] = -1
	for name, instr := range cases {
		m, _ := e.create(instr, e.phone(), "b1")
		e.wantReason(m, "not_eligible")
		if n := e.rows(`instructor_usr_id = $1`, instr); n != 0 {
			t.Errorf("%s: %d invite rows written", name, n)
		}
	}
}

func TestInviteCreateCategoryInvalid(t *testing.T) {
	e := newInviteEnv(t)
	instr, _ := e.instructor()
	for _, cat := range []string{"zz", "B1", "", "b1 "} {
		m, _ := e.create(instr, e.phone(), cat)
		e.wantReason(m, "category_invalid")
	}
	// A disabled value is not a category either.
	e.f.Exec(`UPDATE public.tbl_core_lov SET enabled = false WHERE code = 'c' AND lov_type_id =
		(SELECT lov_type_id FROM public.tbl_core_lov_type WHERE name = 'licence_categories')`)
	m, _ := e.create(instr, e.phone(), "c")
	e.wantReason(m, "category_invalid")
	// not_eligible is checked first.
	other, _ := e.instructorAt("unverified", "active")
	m, _ = e.create(other, e.phone(), "zz")
	e.wantReason(m, "not_eligible")
}

func TestInviteCreateSelfInvite(t *testing.T) {
	e := newInviteEnv(t)
	instr, _ := e.instructor()
	own := e.f.StrRow(`SELECT phone FROM public.tbl_user WHERE usr_id = $1`, instr)
	m, _ := e.create(instr, own, "b1")
	e.wantReason(m, "self_invite")
	if n := e.rows(`instructor_usr_id = $1`, instr); n != 0 {
		t.Fatalf("%d invite rows after a self invite", n)
	}
}

func TestInviteCreateAlreadyOwned(t *testing.T) {
	e := newInviteEnv(t)
	instr, _ := e.instructor()
	phone := e.phone()
	student := e.student(phone)

	pid, _ := startPurchaseRow(e.f, student, "b1")
	m, _ := e.create(instr, phone, "b1")
	e.wantReason(m, "already_owned") // pending
	e.f.Exec(markPaidSQL, pid, nil)
	m, _ = e.create(instr, phone, "b1")
	e.wantReason(m, "already_owned") // paid

	// Another category of the same student is fine; so is the same category for another phone.
	e.mustCreate(instr, phone, "b2")
	e.mustCreate(instr, e.phone(), "b1")

	// A failed purchase does not own the category.
	phone2 := e.phone()
	s2 := e.student(phone2)
	p2, _ := startPurchaseRow(e.f, s2, "c")
	e.f.Exec(markFailedSQL, p2)
	e.mustCreate(instr, phone2, "c")
}

func TestInviteCreateInviteExistsAcrossInstructors(t *testing.T) {
	e := newInviteEnv(t)
	first, _ := e.instructor()
	second, _ := e.instructor()
	phone := e.phone()
	e.mustCreate(first, phone, "b1")

	m, _ := e.create(first, phone, "b1")
	e.wantReason(m, "invite_exists")
	m, _ = e.create(second, phone, "b1")
	e.wantReason(m, "invite_exists")
	// Another category or phone is not blocked.
	e.mustCreate(second, phone, "b2")
	e.mustCreate(second, e.phone(), "b1")
}

func TestInviteCreateDailyLimit(t *testing.T) {
	e := newInviteEnv(t)
	instr, _ := e.instructor()
	other, _ := e.instructor()
	for i := 0; i < 2; i++ {
		if m, _ := e.createWith(instr, e.phone(), "b1", 7, 2); m["ok"] != true {
			t.Fatalf("invite %d: %v", i+1, m)
		}
	}
	m, _ := e.createWith(instr, e.phone(), "b1", 7, 2)
	e.wantReason(m, "daily_limit")
	// The limit is per instructor; a bigger limit lets the same instructor go on; a non-positive limit means 30.
	if m, _ := e.createWith(other, e.phone(), "b1", 7, 2); m["ok"] != true {
		t.Fatalf("another instructor is not limited by the first: %v", m)
	}
	if m, _ := e.createWith(instr, e.phone(), "b1", 7, 3); m["ok"] != true {
		t.Fatalf("a limit of 3 allows the third: %v", m)
	}
	for _, max := range []int{0, -1} {
		if m, _ := e.createWith(instr, e.phone(), "b1", 7, max); m["ok"] != true {
			t.Fatalf("p_daily_max %d must fall back to 30: %v", max, m)
		}
	}
	// Cancelled invites still count towards the day.
	third, _ := e.instructor()
	id, _ := e.mustCreate(third, e.phone(), "b1")
	e.answer(inviteCancelSQL, id, third)
	m, _ = e.createWith(third, e.phone(), "b1", 7, 1)
	e.wantReason(m, "daily_limit")
	// An invite made two days ago (Nairobi time) does not.
	e.f.Exec(`UPDATE public.tbl_student_invite SET date_created = date_created - interval '2 days' WHERE instructor_usr_id = $1`, third)
	if m, _ := e.createWith(third, e.phone(), "b1", 7, 1); m["ok"] != true {
		t.Fatalf("an invite of two days ago must not count: %v", m)
	}
}

func TestInviteExpiredFreesThePhone(t *testing.T) {
	e := newInviteEnv(t)
	first, _ := e.instructor()
	second, _ := e.instructor()
	phone := e.phone()
	id, _ := e.mustCreate(first, phone, "b1")
	m, _ := e.create(second, phone, "b1")
	e.wantReason(m, "invite_exists")

	e.expire(id)
	if got := e.status(id); got != "active" {
		t.Fatalf("an expired row keeps status active in the table, got %s", got)
	}
	e.mustCreate(second, phone, "b1")
}

func TestInviteCancel(t *testing.T) {
	e := newInviteEnv(t)
	owner, _ := e.instructor()
	other, _ := e.instructor()
	phone := e.phone()
	id, hash := e.mustCreate(owner, phone, "b1")

	// Another instructor, and an unknown id, are not_found.
	for _, c := range []struct {
		id  int64
		usr int
	}{{id, other}, {999999999, owner}, {id, -1}} {
		m := e.answer(inviteCancelSQL, c.id, c.usr)
		if m["ok"] != false || m["reason"] != "not_found" {
			t.Fatalf("cancel %d by %d: %v, want not_found", c.id, c.usr, m)
		}
	}
	if got := e.status(id); got != "active" {
		t.Fatalf("status %s after refused cancels", got)
	}

	m := e.answer(inviteCancelSQL, id, owner)
	if m["ok"] != true {
		t.Fatalf("owner cancel: %v", m)
	}
	if !e.f.BoolRow(`SELECT status = 'cancelled' AND cancelled_at IS NOT NULL FROM public.tbl_student_invite WHERE invite_id = $1`, id) {
		t.Fatal("a cancelled invite carries its status and cancelled_at")
	}
	// Cancelled twice, or used: not_active.
	m = e.answer(inviteCancelSQL, id, owner)
	if m["ok"] != false || m["reason"] != "not_active" {
		t.Fatalf("second cancel: %v, want not_active", m)
	}
	used, _ := e.mustCreate(owner, e.phone(), "b2")
	e.f.Exec(`UPDATE public.tbl_student_invite SET status = 'used' WHERE invite_id = $1`, used)
	m = e.answer(inviteCancelSQL, used, owner)
	if m["ok"] != false || m["reason"] != "not_active" {
		t.Fatalf("cancel of a used invite: %v, want not_active", m)
	}
	if got := e.status(used); got != "used" {
		t.Fatalf("a used invite became %s", got)
	}

	// A cancelled invite no longer verifies and frees the phone.
	if !e.f.IsNull(inviteVerifySQL, hash) {
		t.Fatal("a cancelled invite must not verify")
	}
	e.mustCreate(other, phone, "b1")
}

func TestInviteVerify(t *testing.T) {
	e := newInviteEnv(t)
	instr, _ := e.instructor()
	phone := e.phone()
	id, hash := e.mustCreate(instr, phone, "b1")

	raw := e.f.StrRow(inviteVerifySQL, hash)
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	label := e.f.StrRow(`SELECT l.name FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
		WHERE t.name = 'licence_categories' AND l.code = 'b1'`)
	if out["student_first_name"] != "Jane" || out["category_code"] != "b1" || out["category_label"] != label || label == "" || len(out) != 3 {
		t.Fatalf("verify answer %v, want Jane, b1 and the label %q only", out, label)
	}
	if strings.Contains(raw, phone) || strings.Contains(raw, "Wanjiru") {
		t.Fatalf("the verify answer leaks the phone or the surname: %s", raw)
	}

	if !e.f.IsNull(inviteVerifySQL, e.hashOf("NOSUCHCODE")) {
		t.Fatal("an unknown hash must give NULL")
	}
	if !e.f.IsNull(inviteVerifySQL, "") {
		t.Fatal("an empty hash must give NULL")
	}
	e.f.Exec(`UPDATE public.tbl_student_invite SET status = 'used' WHERE invite_id = $1`, id)
	if !e.f.IsNull(inviteVerifySQL, hash) {
		t.Fatal("a used invite must not verify")
	}
	e.f.Exec(`UPDATE public.tbl_student_invite SET status = 'active' WHERE invite_id = $1`, id)
	e.expire(id)
	if !e.f.IsNull(inviteVerifySQL, hash) {
		t.Fatal("an expired invite must not verify")
	}
}

func TestInviteListsFilterOnDerivedStatus(t *testing.T) {
	e := newInviteEnv(t)
	instr, _ := e.instructor()
	other, _ := e.instructor()

	active, _ := e.mustCreate(instr, e.phone(), "b1")
	used, _ := e.mustCreate(instr, e.phone(), "b1")
	cancelled, _ := e.mustCreate(instr, e.phone(), "b1")
	expired, _ := e.mustCreate(instr, e.phone(), "b1")
	foreign, _ := e.mustCreate(other, e.phone(), "b1")
	e.f.Exec(`UPDATE public.tbl_student_invite SET status = 'used', used_at = LOCALTIMESTAMP WHERE invite_id = $1`, used)
	e.answer(inviteCancelSQL, cancelled, instr)
	e.expire(expired)

	for status, want := range map[string]int64{"active": active, "used": used, "cancelled": cancelled, "expired": expired} {
		got := e.list(myInvitesSQL, instr, status, 50, 0)
		if len(got) != 1 || got[0].InviteID != want || got[0].Status != status {
			t.Errorf("my invites with status %s: %v (%+v), want only invite %d", status, inviteIDs(got), got, want)
		}
	}
	all := e.list(myInvitesSQL, instr, "", 50, 0)
	if want := []int64{expired, cancelled, used, active}; fmt.Sprint(inviteIDs(all)) != fmt.Sprint(want) {
		t.Fatalf("all of my invites %v, want newest first %v and not another instructor's", inviteIDs(all), want)
	}
	if nilAll := e.list(myInvitesSQL, instr, nil, 50, 0); len(nilAll) != 4 {
		t.Fatalf("a NULL status gave %d rows, want 4", len(nilAll))
	}
	// The derived status of the expired row, and the keys of the Invite shape.
	var exp inviteJSON
	for _, i := range all {
		if i.InviteID == expired {
			exp = i
		}
	}
	if exp.Status != "expired" || exp.CategoryCode != "b1" || exp.CategoryLabel == "" || exp.StudentName != "Jane Wanjiru" ||
		exp.StudentPhone == "" || exp.ExpiresAt == "" || exp.DateCreated == "" || exp.UsedAt != nil || exp.PurchaseID != nil {
		t.Fatalf("the expired invite %+v is missing a field", exp)
	}
	if exp.InstructorID != nil {
		t.Fatalf("my invites carry no instructor_id: %+v", exp)
	}
	if got := e.list(myInvitesSQL, other, "", 50, 0); len(got) != 1 || got[0].InviteID != foreign {
		t.Fatalf("the other instructor sees %v, want only invite %d", inviteIDs(got), foreign)
	}

	// Staff list: instructor_name and instructor_id are added, the instructor filter and the status filter apply.
	staff := e.list(allInvitesSQL, "", instr, 50, 0)
	if len(staff) != 4 {
		t.Fatalf("staff list for the instructor has %d rows, want 4", len(staff))
	}
	for _, i := range staff {
		if i.InstructorID == nil || *i.InstructorID != int64(instr) || i.InstructorName == nil || *i.InstructorName != "T User" {
			t.Fatalf("staff row %+v must carry instructor_id %d and instructor_name \"T User\"", i, instr)
		}
	}
	if got := e.list(allInvitesSQL, "expired", instr, 50, 0); len(got) != 1 || got[0].InviteID != expired {
		t.Fatalf("staff list expired: %v", inviteIDs(got))
	}
	if got := e.list(allInvitesSQL, "active", other, 50, 0); len(got) != 1 || got[0].InviteID != foreign {
		t.Fatalf("staff list active of the other instructor: %v", inviteIDs(got))
	}
	if got := e.f.StrRow(allInvitesSQL, "used", other, 50, 0); got != "[]" {
		t.Fatalf("an empty staff list is %s, want []", got)
	}
	if got := e.f.StrRow(myInvitesSQL, -1, "", 50, 0); got != "[]" {
		t.Fatalf("an empty own list is %s, want []", got)
	}
}

func TestInviteListPagingClamp(t *testing.T) {
	e := newInviteEnv(t)
	instr, school := e.instructor()
	e.f.Exec(`INSERT INTO public.tbl_student_invite (code_hash, instructor_usr_id, school_id, student_name, student_phone, category_code, status, expires_at)
		SELECT md5(g::text || $3::text) || md5($3::text || g::text), $1, $2, 'Bulk Student', 'BULK-' || g || $3::text, 'b1', 'active', LOCALTIMESTAMP + interval '7 days'
		FROM generate_series(1, 205) g`, instr, school, e.tag())

	for _, c := range []struct{ limit, offset, want int }{
		{0, 0, 50}, {-5, 0, 50}, {1, 0, 1}, {50, 0, 50}, {200, 0, 200}, {201, 0, 200}, {100000, 0, 200},
		{200, 200, 5}, {200, 205, 0}, {200, 1000, 0}, {10, -7, 10},
	} {
		if got := len(e.list(myInvitesSQL, instr, "", c.limit, c.offset)); got != c.want {
			t.Errorf("limit %d offset %d: %d rows, want %d", c.limit, c.offset, got, c.want)
		}
		if got := len(e.list(allInvitesSQL, "", instr, c.limit, c.offset)); got != c.want {
			t.Errorf("staff list limit %d offset %d: %d rows, want %d", c.limit, c.offset, got, c.want)
		}
	}
	// A NULL limit and offset use the defaults.
	if got := len(e.list(myInvitesSQL, instr, "", nil, nil)); got != 50 {
		t.Errorf("NULL limit gave %d rows, want 50", got)
	}
	// Pages do not overlap and run newest first.
	a, b := e.list(myInvitesSQL, instr, "", 3, 0), e.list(myInvitesSQL, instr, "", 3, 3)
	if a[2].InviteID <= b[0].InviteID || a[0].InviteID <= a[1].InviteID {
		t.Fatalf("pages %v and %v are not newest first without overlap", inviteIDs(a), inviteIDs(b))
	}
}

// attribution sets up an instructor, a student account whose phone is the invited phone and an active invite.
func (e *inviteEnv) attribution() (instr, school, student int, phone string, invite int64) {
	e.t.Helper()
	instr, school = e.instructor()
	phone = e.phone()
	student = e.student(phone)
	invite, _ = e.mustCreate(instr, phone, "b1")
	return
}

type purchaseAttribution struct {
	Referrer, Invite, School *int64
}

func (e *inviteEnv) attributionOf(pid int64) purchaseAttribution {
	e.t.Helper()
	raw := e.f.StrRow(`SELECT concat_ws('|', COALESCE(referrer_usr_id::text, '-'), COALESCE(invite_id::text, '-'), COALESCE(school_id::text, '-'))
		FROM public.tbl_purchase WHERE purchase_id = $1`, pid)
	parts := strings.Split(raw, "|")
	parse := func(s string) *int64 {
		if s == "-" {
			return nil
		}
		var n int64
		fmt.Sscan(s, &n)
		return &n
	}
	return purchaseAttribution{Referrer: parse(parts[0]), Invite: parse(parts[1]), School: parse(parts[2])}
}

func TestPurchaseStartAttachesTheInvite(t *testing.T) {
	e := newInviteEnv(t)
	instr, school, student, _, invite := e.attribution()

	pid, _ := startPurchaseRow(e.f, student, "b1")
	a := e.attributionOf(pid)
	if a.Referrer == nil || *a.Referrer != int64(instr) || a.Invite == nil || *a.Invite != invite || a.School == nil || *a.School != int64(school) {
		t.Fatalf("attribution %+v, want referrer %d, invite %d, school %d", a, instr, invite, school)
	}
	if got := e.status(invite); got != "active" {
		t.Fatalf("starting a purchase must leave the invite active until it is paid, got %s", got)
	}
}

func TestPurchaseStartAttachesNothingForOtherPhoneOrCategory(t *testing.T) {
	e := newInviteEnv(t)
	_, _, student, _, invite := e.attribution()

	// A different category of the invited account.
	pid, _ := startPurchaseRow(e.f, student, "b2")
	if a := e.attributionOf(pid); a.Referrer != nil || a.Invite != nil || a.School != nil {
		t.Fatalf("a different category got %+v", a)
	}
	// A different phone (a forwarded link) with the invited category.
	stranger := e.student(e.phone())
	pid2, _ := startPurchaseRow(e.f, stranger, "b1")
	if a := e.attributionOf(pid2); a.Referrer != nil || a.Invite != nil || a.School != nil {
		t.Fatalf("a different phone got %+v", a)
	}
	if got := e.status(invite); got != "active" {
		t.Fatalf("the invite is %s, want it untouched", got)
	}
}

func TestPurchaseStartIgnoresExpiredAndCancelledInvites(t *testing.T) {
	e := newInviteEnv(t)
	instr, _, student, phone, invite := e.attribution()
	e.expire(invite)
	pid, _ := startPurchaseRow(e.f, student, "b1")
	if a := e.attributionOf(pid); a.Invite != nil || a.Referrer != nil {
		t.Fatalf("an expired invite attached: %+v", a)
	}
	e.f.Exec(markFailedSQL, pid)

	// A new invite (the old one expired) works again; once cancelled it does not attach.
	id2, _ := e.mustCreate(instr, phone, "b1")
	e.answer(inviteCancelSQL, id2, instr)
	pid2, _ := startPurchaseRow(e.f, student, "b1")
	if a := e.attributionOf(pid2); a.Invite != nil || a.Referrer != nil {
		t.Fatalf("a cancelled invite attached: %+v", a)
	}
}

func TestFailedPurchaseLeavesTheInviteActive(t *testing.T) {
	e := newInviteEnv(t)
	_, _, student, _, invite := e.attribution()

	pid, _ := startPurchaseRow(e.f, student, "b1")
	e.f.Exec(markFailedSQL, pid)
	if got := e.status(invite); got != "active" {
		t.Fatalf("a failed purchase made the invite %s, want active", got)
	}
	if !e.f.BoolRow(`SELECT used_at IS NULL AND purchase_id IS NULL FROM public.tbl_student_invite WHERE invite_id = $1`, invite) {
		t.Fatal("a failed purchase must not set used_at or purchase_id")
	}
	// The student tries again and the same invite attaches to the new purchase.
	pid2, _ := startPurchaseRow(e.f, student, "b1")
	if a := e.attributionOf(pid2); a.Invite == nil || *a.Invite != invite {
		t.Fatalf("the retry carries %+v, want invite %d", a, invite)
	}
}

func TestMarkPaidUsesTheInviteAndWritesOneCommission(t *testing.T) {
	e := newInviteEnv(t)
	instr, _, student, _, invite := e.attribution()
	pid, _ := startPurchaseRow(e.f, student, "b1")

	e.f.Exec(markPaidSQL, pid, nil)
	if !e.f.BoolRow(`SELECT status = 'used' AND used_at IS NOT NULL AND purchase_id = $2 AND cancelled_at IS NULL
		FROM public.tbl_student_invite WHERE invite_id = $1`, invite, pid) {
		t.Fatal("a paid purchase makes the invite used with used_at and the purchase id")
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_commission WHERE purchase_id = $1`, pid); n != 1 {
		t.Fatalf("%d commission rows, want exactly one", n)
	}
	if !e.f.BoolRow(`SELECT kind = 'referral' AND usr_id = $2 AND earner_role = 'instructor' AND net_amount = 200
		FROM public.tbl_commission WHERE purchase_id = $1`, pid, instr) {
		t.Fatal("the commission must be the instructor's 200 KES referral commission")
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'invite_used' AND resource_id = $1`, invite); n != 1 {
		t.Fatalf("%d invite_used audit rows, want 1", n)
	}

	// A repeat changes nothing: not the invite, not the commission, not the audit.
	snapshot := `SELECT concat_ws('|', status, used_at::text, purchase_id::text, last_updated::text) FROM public.tbl_student_invite WHERE invite_id = $1`
	before := e.f.StrRow(snapshot, invite)
	e.f.Exec(markPaidSQL, pid, nil)
	e.f.Exec(markPaidSQL, pid, nil)
	if after := e.f.StrRow(snapshot, invite); before != after {
		t.Fatalf("a repeat changed the invite: %q -> %q", before, after)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_commission WHERE purchase_id = $1`, pid); n != 1 {
		t.Fatalf("%d commission rows after repeats, want 1", n)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'invite_used' AND resource_id = $1`, invite); n != 1 {
		t.Fatalf("%d invite_used audit rows after repeats, want 1", n)
	}
}

func TestMarkPaidDoesNotResurrectACancelledInvite(t *testing.T) {
	e := newInviteEnv(t)
	instr, _, student, _, invite := e.attribution()
	pid, _ := startPurchaseRow(e.f, student, "b1")
	if m := e.answer(inviteCancelSQL, invite, instr); m["ok"] != true {
		t.Fatalf("cancel: %v", m)
	}
	e.f.Exec(markPaidSQL, pid, nil)
	if !e.f.BoolRow(`SELECT status = 'cancelled' AND used_at IS NULL AND purchase_id IS NULL FROM public.tbl_student_invite WHERE invite_id = $1`, invite) {
		t.Fatal("a cancelled invite must stay cancelled when its purchase is paid")
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'invite_used' AND resource_id = $1`, invite); n != 0 {
		t.Fatalf("%d invite_used audit rows for a cancelled invite, want 0", n)
	}
	if !e.f.BoolRow(`SELECT status = 'paid' FROM public.tbl_purchase WHERE purchase_id = $1`, pid) {
		t.Fatal("the purchase must be paid")
	}
}

func TestMarkPaidWithoutAnInviteIsUnchanged(t *testing.T) {
	e := newInviteEnv(t)
	student := e.student(e.phone())
	pid, _ := startPurchaseRow(e.f, student, "b1")
	e.f.Exec(markPaidSQL, pid, nil)
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_audit_log WHERE action = 'invite_used' AND details ->> 'purchase_id' = $1::bigint::text`, pid); n != 0 {
		t.Fatalf("%d invite_used rows for a purchase without an invite", n)
	}
	if n := e.f.IntRow(`SELECT count(*) FROM public.tbl_commission WHERE purchase_id = $1`, pid); n != 0 {
		t.Fatalf("%d commission rows for a purchase without a referrer", n)
	}
}

func TestInviteAuditRowsHoldIdsOnly(t *testing.T) {
	e := newInviteEnv(t)
	instr, _, student, phone, invite := e.attribution()
	pid, _ := startPurchaseRow(e.f, student, "b1")
	e.f.Exec(markPaidSQL, pid, nil)
	cancelled, hash := e.mustCreate(instr, e.phone(), "b2")
	e.answer(inviteCancelSQL, cancelled, instr)

	rows, err := e.f.Tx.QueryContext(e.f.Ctx, `SELECT action, details::text FROM public.tbl_audit_log
		WHERE action IN ('invite_create', 'invite_cancel', 'invite_used') AND resource = 'invite' AND resource_id IN ($1, $2)`, invite, cancelled)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int{}
	for rows.Next() {
		var action, details string
		if err := rows.Scan(&action, &details); err != nil {
			t.Fatal(err)
		}
		got[action]++
		var d map[string]any
		if err := json.Unmarshal([]byte(details), &d); err != nil {
			t.Fatal(err)
		}
		for k, v := range d {
			if _, isNum := v.(float64); !isNum || !strings.HasSuffix(k, "_id") {
				t.Errorf("%s audit key %s holds %v, want an id", action, k, v)
			}
		}
		for _, secret := range []string{phone, hash, "Jane", "Wanjiru"} {
			if strings.Contains(details, secret) {
				t.Errorf("%s audit details %s hold %q", action, details, secret)
			}
		}
	}
	if got["invite_create"] != 2 || got["invite_cancel"] != 1 || got["invite_used"] != 1 {
		t.Fatalf("audit rows %v, want 2 invite_create, 1 invite_cancel, 1 invite_used", got)
	}
}
