package services_test

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"referral.garipro.com/tests/testutil"
)

// The instructor procedures are exercised on the dev database inside a rolled-back transaction.
// Email, phone, national ID and licence are deterministic ciphertext in production; the SQL only
// compares them, so the tests use readable tokens.

type insFx struct {
	*testutil.Tx
	creator int
}

func newInsFx(t *testing.T) *insFx {
	f := testutil.NewTx(t)
	return &insFx{Tx: f, creator: f.NewUser("content_creator", "ins-cc", true)}
}

func (f *insFx) school(name, county string) int {
	f.T.Helper()
	var id int
	var existing bool
	err := f.Tx.Tx.QueryRowContext(f.Ctx, `CALL public.spo_school_propose($1::text, '', $2::text, NULL, $3::integer, NULL, NULL)`,
		name, county, f.creator).Scan(&id, &existing)
	if err != nil {
		f.T.Fatalf("propose school: %v", err)
	}
	return id
}

func filesJSON(photoMime string) string {
	type file struct {
		Kind      string `json:"kind"`
		Key       string `json:"storage_key"`
		Name      string `json:"file_name"`
		Mime      string `json:"mime_type"`
		SizeBytes int    `json:"size_bytes"`
	}
	list := []file{
		{"id_front", "applications/a/id_front.jpg", "id_front.jpg", "image/jpeg", 100},
		{"id_back", "applications/a/id_back.pdf", "id_back.pdf", "application/pdf", 100},
		{"licence", "applications/a/licence.png", "licence.png", "image/png", 100},
		{"photo", "applications/a/photo", "photo", photoMime, 100},
	}
	b, _ := json.Marshal(list)
	return string(b)
}

type person struct{ tag string }

func (p person) email() string { return "E-" + p.tag }
func (p person) phone() string { return "P-" + p.tag }
func (p person) nid() string   { return "N-" + p.tag }
func (p person) lic() string   { return "L" + p.tag }

const submitSQL = `CALL public.spo_instructor_application_submit($1::text, $2::text, $3::text, $4::text, $5::text, $6::text, $7::text,
	$8::integer, $9::text, $10::text, $11::text, NULL, NULL, $12::jsonb, $13::integer, $14::integer, NULL, NULL, NULL)`

// sub turns the legacy argument list of submitArgs (first, email, phone, national ID, licence, school,
// proposal, town, county, files, approver) into the arguments of the referral-only procedure: the sign-up
// of a person (no approver) rides on a fresh open referral that carries the same email, phone and ID
// (any older open referral of that ID is revoked first); staff entry (an approver) needs none.
func (f *insFx) sub(legacy []any) []any {
	f.T.Helper()
	var ref any
	if legacy[10] == nil {
		f.Exec(`UPDATE public.tbl_instructor_referral SET status = 'revoked' WHERE national_id_number = $1 AND status = 'open'`, legacy[3])
		ref = f.IntRow(`INSERT INTO public.tbl_instructor_referral (token_hash, referrer_usr_id, id_type_id, national_id_number, email, phone, status, expires_at)
			VALUES (md5(random()::text || clock_timestamp()::text), $1, public.fnc_default_id_type_id(), $2, $3, $4, 'open', LOCALTIMESTAMP + INTERVAL '1 day') RETURNING referral_id`,
			f.creator, legacy[3], legacy[1], legacy[2])
	}
	return []any{legacy[0], "Last", legacy[1], legacy[2], "national_id", legacy[3], legacy[4], legacy[5], legacy[6], legacy[7], legacy[8], legacy[9], legacy[10], ref}
}

// submit records an application for p at schoolID (0 = a proposed school named newSchool).
func (f *insFx) submitArgs(p person, schoolID int, newSchool string, files string, approveBy any) []any {
	var sid any
	var ns, nt, nc any
	if schoolID != 0 {
		sid = schoolID
	} else {
		ns, nt, nc = newSchool, "Town", "047"
	}
	return []any{"First-" + p.tag, p.email(), p.phone(), p.nid(), p.lic(), sid, ns, nt, nc, files, approveBy}
}

func (f *insFx) submit(p person, schoolID int, newSchool string, approveBy any) (appID int, linked bool, usr sql.NullInt64) {
	f.T.Helper()
	err := f.Tx.Tx.QueryRowContext(f.Ctx, submitSQL, f.sub(f.submitArgs(p, schoolID, newSchool, filesJSON("image/jpeg"), approveBy))...).Scan(&appID, &linked, &usr)
	if err != nil {
		f.T.Fatalf("submit %s: %v", p.tag, err)
	}
	return
}

func (f *insFx) approve(appID int) (usr int, linked bool) {
	f.T.Helper()
	if err := f.Tx.Tx.QueryRowContext(f.Ctx, `CALL public.spo_instructor_application_approve($1::integer, $2::integer, NULL, NULL)`, appID, f.creator).Scan(&usr, &linked); err != nil {
		f.T.Fatalf("approve: %v", err)
	}
	return
}

func TestInstructorSubmitRules(t *testing.T) {
	f := newInsFx(t)
	school := f.school("Ins Rules School", "047")
	a, b := person{"a"}, person{"b"}

	appID, linked, usr := f.submit(a, school, "", nil)
	if linked || usr.Valid {
		t.Errorf("first application linked=%v usr=%v", linked, usr)
	}
	if got := f.IntRow(`SELECT count(*) FROM public.tbl_instructor_application_file WHERE app_id = $1`, appID); got != 4 {
		t.Errorf("files stored: %d", got)
	}
	if f.StrRow(`SELECT status FROM public.tbl_instructor_application WHERE app_id = $1`, appID) != "pending" {
		t.Error("new application is not pending")
	}
	// No login before approval: no account exists yet.
	if f.IntRow(`SELECT count(*) FROM public.tbl_user WHERE email = $1`, a.email()) != 0 {
		t.Error("an account exists before approval")
	}

	args := func(p person, files string) []any { return f.submitArgs(p, school, "", files, nil) }
	fewFiles := `[{"kind":"id_front","storage_key":"k","file_name":"f.jpg","mime_type":"image/jpeg","size_bytes":10}]`
	f.ExpectCode("P0422", "files_required", "three files missing", submitSQL, f.sub(args(b, fewFiles))...)
	f.ExpectCode("P0422", "photo_must_be_image", "pdf photo", submitSQL, f.sub(args(b, filesJSON("application/pdf")))...)
	f.ExpectCode("P0404", "school_not_found", "unknown school", submitSQL, f.sub(f.submitArgs(b, 999999, "", filesJSON("image/jpeg"), nil))...)

	// Another person: same licence, then same email, then same phone (pending applications count).
	c := person{"c"}
	same := args(c, filesJSON("image/jpeg"))
	same[4] = a.lic()
	f.ExpectCode("P0409", "licence_taken", "licence of a pending application", submitSQL, f.sub(same)...)
	same = args(c, filesJSON("image/jpeg"))
	same[1] = a.email()
	f.ExpectCode("P0409", "contact_taken", "email of a pending application", submitSQL, f.sub(same)...)
	same = args(c, filesJSON("image/jpeg"))
	same[2] = a.phone()
	f.ExpectCode("P0409", "contact_taken", "phone of a pending application", submitSQL, f.sub(same)...)

	// The same person (same national ID) may apply again, with the same contacts.
	if _, l, _ := f.submit(a, school, "", nil); l {
		t.Error("a second pending application is not linked before approval")
	}
	if got := f.IntRow(`SELECT count(*) FROM public.tbl_instructor_application WHERE national_id_number = $1`, a.nid()); got != 2 {
		t.Errorf("applications of a: %d", got)
	}
	// Validation words.
	bad := args(c, filesJSON("image/jpeg"))
	bad[0] = " "
	f.ExpectCode("P0422", "first_name_required", "blank first name", submitSQL, f.sub(bad)...)
	both := f.submitArgs(c, school, "Both", filesJSON("image/jpeg"), nil)
	both[6] = "Both"
	f.ExpectCode("P0422", "invalid_school_choice", "school and proposal", submitSQL, f.sub(both)...)
	none := f.submitArgs(c, 0, "", filesJSON("image/jpeg"), nil)
	none[6] = nil
	f.ExpectCode("P0422", "school_required", "no school", submitSQL, f.sub(none)...)
}

func TestInstructorApproveRejectAndLink(t *testing.T) {
	f := newInsFx(t)
	school := f.school("Ins Approve School", "047")
	a, b := person{"ap-a"}, person{"ap-b"}

	app1, _, _ := f.submit(a, school, "", nil)
	users := f.IntRow(`SELECT count(*) FROM public.tbl_user`)
	usr, linked := f.approve(app1)
	if linked {
		t.Error("first approval must not be linked")
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_user`) != users+1 {
		t.Error("approval did not create one account")
	}
	if f.StrRow(`SELECT role FROM public.tbl_user WHERE usr_id = $1`, usr) != "instructor" ||
		!f.BoolRow(`SELECT enabled FROM public.tbl_user WHERE usr_id = $1`, usr) {
		t.Error("account is not an enabled instructor")
	}
	if !f.BoolRow(`SELECT public.fnc_check_user_action($1, 'instructors.read_own')`, usr) {
		t.Error("the new instructor holds no instructor permission (tbl_user_role missing)")
	}
	if f.StrRow(`SELECT status || '/' || school_id::text FROM public.tbl_instructor_profile WHERE usr_id = $1`, usr) != "active/"+strconv.Itoa(school) {
		t.Error("profile not active at the school")
	}
	f.ExpectCode("P0409", "application_not_pending", "approve twice", `CALL public.spo_instructor_application_approve($1::integer, $2::integer, NULL, NULL)`, app1, f.creator)
	f.ExpectCode("P0422", "reason_required", "reject without reason", `CALL public.spo_instructor_application_reject($1::integer, $2::integer, ' ')`, app1, f.creator)

	// Same national ID applies again: linked at submit, approval only adds the files (no new account).
	app2, l, _ := f.submit(a, school, "", nil)
	if !l {
		t.Error("an application of an existing instructor must be linked")
	}
	if f.IntRow(`SELECT linked_usr_id FROM public.tbl_instructor_application WHERE app_id = $1`, app2) != usr {
		t.Error("linked_usr_id not set")
	}
	users = f.IntRow(`SELECT count(*) FROM public.tbl_user`)
	usr2, l2 := f.approve(app2)
	if usr2 != usr || !l2 || f.IntRow(`SELECT count(*) FROM public.tbl_user`) != users {
		t.Errorf("linked approval usr=%d linked=%v", usr2, l2)
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_instructor_profile WHERE usr_id = $1`, usr) != 1 {
		t.Error("more than one profile for one person")
	}

	// Another person cannot take the licence or the contacts of an instructor.
	dup := f.submitArgs(b, school, "", filesJSON("image/jpeg"), nil)
	dup[4] = a.lic()
	f.ExpectCode("P0409", "licence_taken", "licence of an instructor", submitSQL, f.sub(dup)...)
	dup = f.submitArgs(b, school, "", filesJSON("image/jpeg"), nil)
	dup[1] = a.email()
	f.ExpectCode("P0409", "contact_taken", "email of an instructor", submitSQL, f.sub(dup)...)

	// Reject keeps the application and creates nothing, a proposed school included.
	app3, _, _ := f.submit(b, 0, "Rejected New School", nil)
	f.Exec(`CALL public.spo_instructor_application_reject($1::integer, $2::integer, 'Not a licensed instructor')`, app3, f.creator)
	if f.StrRow(`SELECT status || '/' || decision_reason FROM public.tbl_instructor_application WHERE app_id = $1`, app3) != "rejected/Not a licensed instructor" {
		t.Error("rejection not recorded")
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_school_registry WHERE name = 'Rejected New School'`) != 0 {
		t.Error("a rejected application created its school")
	}
	f.ExpectCode("P0409", "application_not_pending", "reject twice", `CALL public.spo_instructor_application_reject($1::integer, $2::integer, 'again')`, app3, f.creator)
	if f.IntRow(`SELECT count(*) FROM public.tbl_instructor_application_file WHERE app_id = $1`, app3) != 4 {
		t.Error("files of a rejected application were not kept")
	}

	// A proposed school is created on approval with the new instructor as its creator. Reapplying after
	// a rejection is allowed.
	app4, _, _ := f.submit(b, 0, "Fresh New School", nil)
	if f.IntRow(`SELECT count(*) FROM public.tbl_school_registry WHERE name = 'Fresh New School'`) != 0 {
		t.Error("the school was created before approval")
	}
	usrB, _ := f.approve(app4)
	if f.IntRow(`SELECT created_by FROM public.tbl_school_registry WHERE name = 'Fresh New School'`) != usrB {
		t.Error("the new school is not created by the new instructor")
	}
	if f.StrRow(`SELECT s.name FROM public.tbl_instructor_profile p JOIN public.tbl_school_registry s USING (school_id) WHERE p.usr_id = $1`, usrB) != "Fresh New School" {
		t.Error("profile not placed at the created school")
	}
	if f.IntRow(`SELECT school_id FROM public.tbl_instructor_application WHERE app_id = $1`, app4) == 0 {
		t.Error("approved application does not name the created school")
	}
}

func TestInstructorStaffAddApprovesAtOnce(t *testing.T) {
	f := newInsFx(t)
	school := f.school("Ins Staff Add School", "047")
	appID, _, usr := f.submit(person{"sa"}, school, "", f.creator)
	if !usr.Valid {
		t.Fatal("staff add returned no account")
	}
	if f.StrRow(`SELECT status FROM public.tbl_instructor_application WHERE app_id = $1`, appID) != "approved" {
		t.Error("staff-added application not approved")
	}
	if f.IntRow(`SELECT decided_by FROM public.tbl_instructor_application WHERE app_id = $1`, appID) != f.creator {
		t.Error("decided_by is not the staff member")
	}
}

func TestInstructorEdit(t *testing.T) {
	f := newInsFx(t)
	school := f.school("Ins Edit School", "047")
	other := f.school("Ins Edit Other", "047")
	a, b := person{"ed-a"}, person{"ed-b"}
	app, _, _ := f.submit(a, school, "", nil)
	f.submit(b, school, "", nil)

	const edit = `CALL public.spo_instructor_application_edit($1::integer, $2::integer, $3::text, $4::text, NULL, $5::text, NULL, NULL, NULL,
		$6::integer, $7::text, NULL, $8::text, NULL, $9::text, $10::boolean)`
	run := func(reason any, first any, email any, schoolID any, ns any, county any, branch any, given bool) []any {
		return []any{app, f.creator, reason, first, email, schoolID, ns, county, branch, given}
	}
	f.ExpectCode("P0422", "reason_required", "no reason", edit, run(" ", "New", nil, nil, nil, nil, nil, false)...)
	f.ExpectCode("P0422", "no_change", "same values", edit, run("typo", "First-"+a.tag, a.email(), school, nil, nil, nil, false)...)
	f.ExpectCode("P0409", "contact_taken", "email of another pending applicant", edit, run("typo", nil, b.email(), nil, nil, nil, nil, false)...)

	f.Exec(edit, run("fix name and email", "Corrected", "E-new", other, nil, nil, "Mombasa Road", true)...)
	if got := f.StrRow(`SELECT first_name || '/' || email || '/' || school_id::text || '/' || branch_text FROM public.tbl_instructor_application WHERE app_id = $1`, app); got != "Corrected/E-new/"+strconv.Itoa(other)+"/Mombasa Road" {
		t.Errorf("edited row: %s", got)
	}
	if got := f.StrRow(`SELECT fields::text FROM public.tbl_instructor_application_edit WHERE app_id = $1`, app); got != `["first_name", "email", "school", "branch_text"]` {
		t.Errorf("edit fields: %s", got)
	}
	// A proposal replaces the school; a blank branch clears it.
	f.Exec(edit, run("another school", nil, nil, nil, "Edit Proposal School", "042", "", true)...)
	if f.StrRow(`SELECT COALESCE(school_id::text, 'null') || '/' || new_school_name || '/' || COALESCE(branch_text, 'null') FROM public.tbl_instructor_application WHERE app_id = $1`, app) != "null/Edit Proposal School/null" {
		t.Error("proposal edit")
	}
	if got := f.StrRow(`SELECT (public.fnc_get_instructor_application($1) -> 0 -> 'edits' -> 0 ->> 'reason')`, app); got != "fix name and email" {
		t.Errorf("detail edits: %q", got)
	}
	f.Exec(`CALL public.spo_instructor_application_reject($1::integer, $2::integer, 'no')`, app, f.creator)
	f.ExpectCode("P0409", "application_not_pending", "edit after decision", edit, run("late", "Late", nil, nil, nil, nil, nil, false)...)
}

func TestInstructorSuspendReinstateAndPlacement(t *testing.T) {
	f := newInsFx(t)
	s1 := f.school("Ins Place One", "047")
	s2 := f.school("Ins Place Two", "047")
	appID, _, _ := f.submit(person{"pl"}, s1, "", nil)
	usr, _ := f.approve(appID)

	f.Exec(`CALL public.spo_instructor_suspend($1::integer, $2::integer, 'complaint', 'School letter')`, usr, f.creator)
	if f.BoolRow(`SELECT enabled FROM public.tbl_user WHERE usr_id = $1`, usr) {
		t.Error("suspended instructor can still sign in")
	}
	if f.BoolRow(`SELECT (public.fnc_get_user_session_state($1) ->> 'enabled')::boolean`, usr) {
		t.Error("session state still enabled")
	}
	f.ExpectCode("P0409", "already_suspended", "suspend twice", `CALL public.spo_instructor_suspend($1::integer, $2::integer, 'again', 'src')`, usr, f.creator)
	f.ExpectCode("P0422", "source_required", "no source", `CALL public.spo_instructor_reinstate($1::integer, $2::integer, 'ok', ' ')`, usr, f.creator)
	if f.IntRow(`SELECT (public.fnc_list_instructors('suspended', NULL, NULL, NULL, NULL, NULL, 200, 0) ->> 'total')::int`) < 1 {
		t.Error("suspended list is empty")
	}
	f.Exec(`CALL public.spo_instructor_reinstate($1::integer, $2::integer, 'resolved', 'Support ticket')`, usr, f.creator)
	if !f.BoolRow(`SELECT enabled FROM public.tbl_user WHERE usr_id = $1`, usr) {
		t.Error("reinstated instructor cannot sign in")
	}
	f.ExpectCode("P0409", "not_suspended", "reinstate twice", `CALL public.spo_instructor_reinstate($1::integer, $2::integer, 'again', 'src')`, usr, f.creator)
	if f.IntRow(`SELECT jsonb_array_length(public.fnc_get_instructor($1) -> 0 -> 'status_events')`, usr) != 2 {
		t.Error("status events not recorded")
	}

	const change = `CALL public.spo_instructor_change_school($1::integer, $2::integer, $3::text, $4::integer, NULL, NULL, NULL, NULL, $5::text, $6::boolean)`
	f.Exec(`CALL public.spo_instructor_set_branch($1::integer, $1::integer, 'Westlands')`, usr)
	f.ExpectCode("P0422", "no_change", "same branch", `CALL public.spo_instructor_set_branch($1::integer, $1::integer, 'Westlands')`, usr)
	f.Exec(change, usr, usr, nil, s2, nil, false)
	if f.StrRow(`SELECT school_id::text || '/' || COALESCE(branch_text, 'null') FROM public.tbl_instructor_profile WHERE usr_id = $1`, usr) != strconv.Itoa(s2)+"/null" {
		t.Error("changing school must clear the branch")
	}
	f.Exec(change, usr, f.creator, "moved by staff", s1, "Kilimani", true)
	if f.StrRow(`SELECT school_id::text || '/' || branch_text FROM public.tbl_instructor_profile WHERE usr_id = $1`, usr) != strconv.Itoa(s1)+"/Kilimani" {
		t.Error("branch given with the school change was not kept")
	}
	f.ExpectCode("P0422", "no_change", "same school and branch", change, usr, f.creator, "x", s1, nil, false)
	f.ExpectCode("P0404", "school_not_found", "unknown school", change, usr, usr, nil, 999999, nil, false)
	// Placement history: set_branch, own school change, staff change, with the reason only on the last.
	if got := f.IntRow(`SELECT jsonb_array_length(public.fnc_get_my_instructor($1) -> 0 -> 'placement_changes')`, usr); got != 3 {
		t.Errorf("placement changes: %d", got)
	}
	if f.StrRow(`SELECT public.fnc_get_my_instructor($1) -> 0 -> 'placement_changes' -> 0 ->> 'reason'`, usr) != "moved by staff" {
		t.Error("newest placement change must come first with its reason")
	}
	if !f.IsNull(`SELECT public.fnc_get_my_instructor($1) -> 0 -> 'placement_changes' -> 2 ->> 'reason'`, usr) {
		t.Error("the instructor's own change must have no reason")
	}
	if !f.IsNull(`SELECT public.fnc_get_my_instructor($1) -> 0 ->> 'status_events'`, usr) {
		t.Error("the own view must not carry status events")
	}
	// A proposal by the instructor creates an unverified school with the instructor as creator.
	f.Exec(`CALL public.spo_instructor_change_school($1::integer, $1::integer, NULL, NULL, 'Own Proposed School', '', '047', NULL, NULL, FALSE)`, usr)
	if f.IntRow(`SELECT created_by FROM public.tbl_school_registry WHERE name = 'Own Proposed School'`) != usr {
		t.Error("proposed school creator")
	}
}

func TestInstructorSchoolMergeRepoints(t *testing.T) {
	f := newInsFx(t)
	from := f.school("Ins Merge From", "047")
	into := f.school("Ins Merge Into", "047")
	appID, _, _ := f.submit(person{"mg"}, from, "", nil)
	pending, _, _ := f.submit(person{"mg-pending"}, from, "", nil)
	usr, _ := f.approve(appID)
	if f.IntRow(`SELECT jsonb_array_length(public.fnc_list_school_instructor_contacts($1))`, from) != 1 {
		t.Error("contacts before the merge")
	}
	f.Exec(`CALL public.spo_school_merge($1::integer, $2::integer, $3::integer)`, from, into, f.creator)
	if f.IntRow(`SELECT school_id FROM public.tbl_instructor_profile WHERE usr_id = $1`, usr) != into {
		t.Error("instructor profile not repointed")
	}
	if f.IntRow(`SELECT school_id FROM public.tbl_instructor_application WHERE app_id = $1`, pending) != into {
		t.Error("pending application not repointed")
	}
	if f.IntRow(`SELECT school_id FROM public.tbl_instructor_application WHERE app_id = $1`, appID) != from {
		t.Error("a decided application must keep its school")
	}
	if f.StrRow(`SELECT reason FROM public.tbl_instructor_placement_change WHERE usr_id = $1`, usr) != "School merged into another school" {
		t.Error("merge move not recorded")
	}
	if f.IntRow(`SELECT jsonb_array_length(public.fnc_list_school_instructor_contacts($1))`, from) != 0 ||
		f.IntRow(`SELECT jsonb_array_length(public.fnc_list_school_instructor_contacts($1))`, into) != 1 {
		t.Error("contacts after the merge")
	}
	// Submitting to the merged school is refused.
	f.ExpectCode("P0409", "school_merged", "merged school", submitSQL, f.sub(f.submitArgs(person{"mg2"}, from, "", filesJSON("image/jpeg"), nil))...)
}

func TestSchoolEditProcedure(t *testing.T) {
	f := newInsFx(t)
	s1 := f.school("Edit Target School", "047")
	s2 := f.school("Edit Other School", "047")
	const edit = `CALL public.spo_school_edit($1::integer, $2::integer, $3::text, $4::text, $5::text, $6::text, $7::text)`
	f.ExpectCode("P0422", "reason_required", "no reason", edit, s1, f.creator, "", "New Name", nil, nil, nil)
	f.ExpectCode("P0422", "no_change", "nothing given", edit, s1, f.creator, "r", nil, nil, nil, nil)
	f.ExpectCode("P0422", "no_change", "same values", edit, s1, f.creator, "r", "Edit Target School", "", "047", nil)
	f.ExpectCode("P0409", "school_exists", "name of another school", edit, s1, f.creator, "r", "Edit Other School", nil, nil, nil)
	f.ExpectCode("P0409", "school_exists", "name without filler words", edit, s1, f.creator, "r", "The Edit Other Driving School Ltd", nil, nil, nil)
	f.ExpectCode("P0404", "school_not_found", "unknown school", edit, 999999, f.creator, "r", "X Name", nil, nil, nil)
	f.ExpectCode("P0422", "name_too_long", "long name", edit, s1, f.creator, "r", strings.Repeat("a", 151), nil, nil, nil)

	// The clashing school's id travels in DETAIL.
	_, err := f.Tx.Tx.ExecContext(f.Ctx, "SAVEPOINT d")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Tx.Tx.ExecContext(f.Ctx, edit, s1, f.creator, "r", "Edit Other School", nil, nil, nil)
	f.Exec("ROLLBACK TO SAVEPOINT d")
	if err == nil || !strings.Contains(err.Error(), "school_exists") {
		t.Fatalf("expected school_exists, got %v", err)
	}

	f.Exec(edit, s1, f.creator, "licence added and renamed", "Edit Renamed School", "Karen", nil, "LIC-1")
	if f.StrRow(`SELECT name || '/' || normalised_name || '/' || town || '/' || licence_number FROM public.tbl_school_registry WHERE school_id = $1`, s1) != "Edit Renamed School/edit renamed school/Karen/LIC-1" {
		t.Error("edited school row")
	}
	if f.IntRow(`SELECT count(*) FROM public.tbl_school_edit WHERE school_id = $1 AND edited_by = $2`, s1, f.creator) != 1 {
		t.Error("edit not recorded")
	}
	f.Exec(edit, s1, f.creator, "clear licence", nil, nil, nil, "")
	if !f.IsNull(`SELECT licence_number FROM public.tbl_school_registry WHERE school_id = $1`, s1) {
		t.Error("blank licence must clear it")
	}
	f.Exec(`CALL public.spo_school_merge($1::integer, $2::integer, $3::integer)`, s2, s1, f.creator)
	f.ExpectCode("P0409", "school_merged", "merged school", edit, s2, f.creator, "r", "Whatever Name", nil, nil, nil)
	if got := f.StrRow(`SELECT (public.fnc_get_school_proposer($1) -> 0 ->> 'role')`, s1); got != "content_creator" {
		t.Errorf("proposer role %q", got)
	}
}

func TestUserCreateStaffProcedure(t *testing.T) {
	f := newInsFx(t)
	const create = `CALL public.spo_user_create_staff($1::text, $2::text, $3::text, $4::text, $5::text, $6::integer, NULL)`
	var id int
	if err := f.Tx.Tx.QueryRowContext(f.Ctx, create, "Ann", "Staff", "E-staff", "P-staff", "content_creator", f.creator).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if !f.BoolRow(`SELECT public.fnc_check_user_action($1, 'schools.create')`, id) || f.BoolRow(`SELECT public.fnc_check_user_action($1, 'staff_users.create')`, id) {
		t.Error("a created content creator must hold the creator permissions only")
	}
	f.ExpectCode("P0409", "contact_taken", "email", create, "B", "C", "E-staff", "P-other", "content_creator", f.creator)
	f.ExpectCode("P0409", "contact_taken", "phone", create, "B", "C", "E-other", "P-staff", "content_creator", f.creator)
	f.ExpectCode("P0422", "invalid_role", "admin role", create, "B", "C", "E-x", "P-x", "admin", f.creator)
	f.ExpectCode("P0422", "last_name_required", "blank name", create, "B", " ", "E-x", "P-x", "content_creator", f.creator)
}

func TestInstructorListsAndFileLookup(t *testing.T) {
	f := newInsFx(t)
	school := f.school("Ins List School", "047")
	a, b := person{"ls-a"}, person{"ls-b"}
	app, _, _ := f.submit(a, school, "", nil)
	f.submit(b, school, "", nil)
	usr, _ := f.approve(app)

	count := func(q string, args ...any) int {
		return f.IntRow(`SELECT (public.fnc_list_instructor_applications(`+q+`) ->> 'total')::int`, args...)
	}
	if count(`NULL, NULL, $1, NULL, NULL, NULL, 50, 0`, a.email()) != 1 {
		t.Error("exact email match")
	}
	if count(`NULL, NULL, NULL, NULL, $1, NULL, 50, 0`, b.nid()) != 1 {
		t.Error("exact national ID match")
	}
	if count(`NULL, NULL, NULL, NULL, NULL, $1, 50, 0`, a.lic()) != 1 {
		t.Error("exact licence match")
	}
	if count(`NULL, 'First-ls-', NULL, NULL, NULL, NULL, 50, 0`) != 2 {
		t.Error("name substring match")
	}
	if count(`NULL, 'first_ls%', NULL, NULL, NULL, NULL, 50, 0`) != 0 {
		t.Error("% and _ must be escaped")
	}
	if count(`'pending', NULL, NULL, NULL, NULL, NULL, 50, 0`) < 1 || count(`'approved', NULL, NULL, NULL, NULL, NULL, 50, 0`) < 1 {
		t.Error("status filter")
	}
	f.ExpectCode("P0422", "invalid_status", "status", `SELECT public.fnc_list_instructor_applications('nope', NULL, NULL, NULL, NULL, NULL, 10, 0)`)
	if f.IntRow(`SELECT (public.fnc_list_instructors(NULL, NULL, $1, NULL, NULL, NULL, 10, 0) ->> 'total')::int`, a.email()) != 1 {
		t.Error("instructor list by email")
	}
	if f.IntRow(`SELECT (public.fnc_list_instructors(NULL, NULL, NULL, NULL, NULL, $1, 10, 0) ->> 'total')::int`, b.lic()) != 0 {
		t.Error("an unapproved person is no instructor")
	}

	fileID := f.IntRow(`SELECT file_id FROM public.tbl_instructor_application_file WHERE app_id = $1 AND kind = 'photo'`, app)
	if f.IntRow(`SELECT jsonb_array_length(public.fnc_get_application_file($1, $2, NULL))`, app, fileID) != 1 {
		t.Error("staff file lookup")
	}
	if f.IntRow(`SELECT jsonb_array_length(public.fnc_get_application_file($1, $2, $3))`, app, fileID, usr) != 1 {
		t.Error("owner file lookup")
	}
	if f.IntRow(`SELECT jsonb_array_length(public.fnc_get_application_file($1, $2, $3))`, app, fileID, f.creator) != 0 {
		t.Error("another account must not reach the file")
	}
	// The application JSON never carries a storage key.
	if strings.Contains(f.StrRow(`SELECT public.fnc_instructor_application_json($1)::text`, app), "storage_key") {
		t.Error("storage key leaked into the application JSON")
	}
	if strings.Contains(f.StrRow(`SELECT public.fnc_get_instructor($1)::text`, usr), "storage_key") {
		t.Error("storage key leaked into the instructor JSON")
	}
}
