package services_test

import (
	"testing"

	"referral.garipro.com/tests/testutil"
)

var creatorPermissions = []string{
	"schools.create", "schools.verify", "schools.edit", "schools.merge",
	"applications.read", "applications.edit", "applications.approve", "applications.reject", "applications.read_files",
	"instructors.create", "instructors.read", "instructors.suspend", "instructors.reinstate", "instructors.change_placement",
	"referrals.create", "referrals.read_all", "referrals.revoke",
	"commissions.read_own", "payout_details.manage_own",
}

var instructorPermissions = []string{"instructors.read_own", "instructors.change_own_school", "instructors.change_own_branch",
	"referrals.create", "referrals.read_own", "commissions.read_own", "payout_details.manage_own", "invites.create", "invites.read_own"}

var studentPermissions = []string{"purchases.create", "purchases.read_own"}

func TestRBACSeedAndChecks(t *testing.T) {
	f := testutil.NewTx(t)
	check := `SELECT public.fnc_check_user_action($1, $2)`
	admin := f.NewUser("admin", "admin", true)
	creator := f.NewUser("content_creator", "creator", true)
	instructor := f.NewUser("instructor", "instructor", true)
	student := f.NewUser("student", "student", true)
	disabled := f.NewUser("admin", "disabled", false)

	total := f.IntRow(`SELECT count(*) FROM public.tbl_permission`)
	if total < 20 {
		t.Fatalf("catalogue has %d permissions", total)
	}
	// R4 added six permissions (29 to 35), R3 added three more (35 to 38).
	if total != 38 {
		t.Fatalf("catalogue has %d permissions, want 38", total)
	}

	rows, err := f.Tx.QueryContext(f.Ctx, `SELECT name FROM public.tbl_permission`)
	if err != nil {
		t.Fatal(err)
	}
	var catalogue []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		catalogue = append(catalogue, n)
	}
	rows.Close()

	inList := func(list []string, n string) bool {
		for _, x := range list {
			if x == n {
				return true
			}
		}
		return false
	}
	for _, n := range catalogue {
		if !f.BoolRow(check, admin, n) {
			t.Errorf("admin denied %s", n)
		}
		if got, want := f.BoolRow(check, creator, n), inList(creatorPermissions, n); got != want {
			t.Errorf("content_creator %s = %v, want %v", n, got, want)
		}
		if got, want := f.BoolRow(check, instructor, n), inList(instructorPermissions, n); got != want {
			t.Errorf("instructor %s = %v, want %v", n, got, want)
		}
		if n == "payments.resolve" && f.BoolRow(check, instructor, n) {
			t.Error("instructor allowed payments.resolve")
		}
		if got, want := f.BoolRow(check, student, n), inList(studentPermissions, n); got != want {
			t.Errorf("student %s = %v, want %v", n, got, want)
		}
		if f.BoolRow(check, disabled, n) {
			t.Errorf("disabled user allowed %s", n)
		}
	}
	for _, n := range []string{"staff_users.create", "payments.read_all", "payments.read_stuck", "payments.resolve", "lov.manage"} {
		if f.BoolRow(check, creator, n) {
			t.Errorf("content_creator allowed %s", n)
		}
	}
	// R4: the earner permissions go to instructor and content_creator, the staff ones to admin only, none to a student.
	earnerOwn := []string{"commissions.read_own", "payout_details.manage_own"}
	staffOnly := []string{"commissions.read_all", "payouts.read_all", "payouts.manage", "purchases.refund"}
	for _, n := range append(append([]string{}, earnerOwn...), staffOnly...) {
		if !f.BoolRow(check, admin, n) {
			t.Errorf("admin denied %s", n)
		}
		if f.BoolRow(check, student, n) {
			t.Errorf("student allowed %s", n)
		}
	}
	for _, n := range earnerOwn {
		if !f.BoolRow(check, instructor, n) || !f.BoolRow(check, creator, n) {
			t.Errorf("instructor and content_creator must hold %s", n)
		}
	}
	for _, n := range staffOnly {
		if f.BoolRow(check, instructor, n) || f.BoolRow(check, creator, n) {
			t.Errorf("instructor or content_creator allowed %s", n)
		}
	}
	// R3: the instructor creates and reads their own invites, the admin reads them all (and holds every permission);
	// a student and a content creator hold none of the three.
	for _, n := range []string{"invites.create", "invites.read_own", "invites.read_all"} {
		if !f.BoolRow(check, admin, n) {
			t.Errorf("admin denied %s", n)
		}
		if f.BoolRow(check, student, n) || f.BoolRow(check, creator, n) {
			t.Errorf("student or content_creator allowed %s", n)
		}
		if got, want := f.BoolRow(check, instructor, n), n != "invites.read_all"; got != want {
			t.Errorf("instructor %s = %v, want %v", n, got, want)
		}
	}
	if f.BoolRow(check, 0, "schools.create") || f.BoolRow(check, -1, "schools.create") {
		t.Error("unknown user allowed")
	}

	if got := f.IntRow(`SELECT jsonb_array_length(public.fnc_get_user_permissions($1))`, creator); got != len(creatorPermissions) {
		t.Errorf("creator permissions list has %d", got)
	}
	if got := f.IntRow(`SELECT jsonb_array_length(public.fnc_get_user_permissions($1))`, disabled); got != 0 {
		t.Errorf("disabled permissions list has %d", got)
	}
}

func TestRBACSessionState(t *testing.T) {
	f := testutil.NewTx(t)
	creator := f.NewUser("content_creator", "state-cc", true)
	disabled := f.NewUser("instructor", "state-off", false)
	if got := f.StrRow(`SELECT public.fnc_get_user_session_state($1) ->> 'role'`, creator); got != "content_creator" {
		t.Errorf("role %q", got)
	}
	if got := f.StrRow(`SELECT public.fnc_get_user_session_state($1) ->> 'enabled'`, creator); got != "true" {
		t.Errorf("enabled %q", got)
	}
	if got := f.StrRow(`SELECT public.fnc_get_user_session_state($1) ->> 'enabled'`, disabled); got != "false" {
		t.Errorf("disabled enabled %q", got)
	}
	if !f.IsNull(`SELECT public.fnc_get_user_session_state(-1)`) {
		t.Error("missing user must give NULL")
	}
}

func TestRBACAssignRoleIdempotent(t *testing.T) {
	f := testutil.NewTx(t)
	u := f.NewUser("student", "assign", true)
	f.Exec(`CALL public.spo_rbac_assign_role_to_user($1::integer, 'instructor')`, u)
	f.Exec(`CALL public.spo_rbac_assign_role_to_user($1::integer, 'instructor')`, u)
	if got := f.IntRow(`SELECT count(*) FROM public.tbl_user_role ur JOIN public.tbl_role r USING (role_id) WHERE ur.usr_id = $1 AND r.name = 'instructor'`, u); got != 1 {
		t.Errorf("instructor rows: %d", got)
	}
	if !f.BoolRow(`SELECT public.fnc_check_user_action($1, 'instructors.read_own')`, u) {
		t.Error("assigned role grants nothing")
	}
	f.ExpectCode("P0404", "role_not_found", "unknown role", `CALL public.spo_rbac_assign_role_to_user($1::integer, 'nope')`, u)
	f.ExpectCode("P0404", "user_not_found", "unknown user", `CALL public.spo_rbac_assign_role_to_user(-5, 'student')`)
}
