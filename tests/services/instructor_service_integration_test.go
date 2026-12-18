package services_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The service round trip runs against the dev database through the real db layer (encryption
// included), so it COMMITS; every row it creates carries the name prefix "SvcTest" and is removed
// again by the cleanup. Storage and the notice sender are swapped: nothing real is sent or stored.

const svcPrefix = "SvcTest"

type sentNotice struct{ to, subject, body string }

type noticeLog struct {
	mu     sync.Mutex
	emails []sentNotice
	sms    []sentNotice
}

func (n *noticeLog) reset() {
	n.mu.Lock()
	n.emails, n.sms = nil, nil
	n.mu.Unlock()
}

func (n *noticeLog) emailTo(to string) []sentNotice {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []sentNotice
	for _, e := range n.emails {
		if e.to == to {
			out = append(out, e)
		}
	}
	return out
}

func (n *noticeLog) smsTo(to string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := 0
	for _, e := range n.sms {
		if e.to == to {
			c++
		}
	}
	return c
}

func cleanupSvc(conn *sql.DB, auditBaseline int64) {
	stmts := []string{
		`DELETE FROM public.tbl_instructor_referral WHERE referrer_usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_instructor_application_file WHERE app_id IN (SELECT app_id FROM public.tbl_instructor_application WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_instructor_application_edit WHERE app_id IN (SELECT app_id FROM public.tbl_instructor_application WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_instructor_application WHERE first_name LIKE 'SvcTest%'`,
		`DELETE FROM public.tbl_instructor_placement_change WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_instructor_status_event WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_instructor_profile WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_school_edit WHERE school_id IN (SELECT school_id FROM public.tbl_school_registry WHERE name LIKE 'SvcTest %')`,
		`DELETE FROM public.tbl_school_registry WHERE name LIKE 'SvcTest %'`,
		`DELETE FROM public.tbl_user_role WHERE usr_id IN (SELECT usr_id FROM public.tbl_user WHERE first_name LIKE 'SvcTest%')`,
		`DELETE FROM public.tbl_user WHERE first_name LIKE 'SvcTest%'`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			fmt.Printf("cleanup failed: %v (%s)\n", err, s)
		}
	}
	conn.Exec(`DELETE FROM public.tbl_audit_log WHERE audit_id > $1`, auditBaseline)
}

func svcFile(content []byte, name string) models.UploadFile {
	return models.UploadFile{Name: name, Size: int64(len(content)), Reader: bytes.NewReader(content)}
}

func TestInstructorServiceRoundTrip(t *testing.T) {
	conn := testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
	var baseline int64
	conn.QueryRow(`SELECT COALESCE(max(audit_id), 0) FROM public.tbl_audit_log`).Scan(&baseline)
	cleanupSvc(conn, baseline)
	t.Cleanup(func() { cleanupSvc(conn, baseline) })

	log := &noticeLog{}
	restore := services.SetNoticeSenderForTest(services.NoticeSender{
		Email: func(to, subject, body string) error {
			log.mu.Lock()
			log.emails = append(log.emails, sentNotice{to, subject, body})
			log.mu.Unlock()
			return nil
		},
		SMS: func(phone, message string) error {
			log.mu.Lock()
			log.sms = append(log.sms, sentNotice{phone, "", message})
			log.mu.Unlock()
			return nil
		},
	})
	t.Cleanup(restore)

	var putKeys, removed []string
	oldPut, oldPresign, oldRemove := services.PutObjectFn, services.PresignObjectFn, services.RemoveObjectFn
	services.PutObjectFn = func(_ context.Context, key string, r io.Reader, size int64, _ string) error {
		io.Copy(io.Discard, r)
		putKeys = append(putKeys, key)
		return nil
	}
	services.PresignObjectFn = func(_ context.Context, key, name string, _ time.Duration) (string, error) {
		return "https://files.example.invalid/signed?name=" + name, nil
	}
	services.RemoveObjectFn = func(_ context.Context, key string) error { removed = append(removed, key); return nil }
	t.Cleanup(func() {
		services.PutObjectFn, services.PresignObjectFn, services.RemoveObjectFn = oldPut, oldPresign, oldRemove
	})

	t.Setenv("JWT_SECRET_KEY", "svc-test-secret-svc-test-secret-0123")
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	digits := stamp[len(stamp)-9:]
	email := "svctest" + digits + "@example.invalid"
	phone := "+2547" + digits[:8]
	nid := "SVC" + digits
	licence := "svc-" + digits
	licenceStored := "SVC" + digits

	// A staff actor (committed; removed by the cleanup).
	var adminID int
	if err := conn.QueryRow(`INSERT INTO public.tbl_user (first_name, last_name, email, phone, role) VALUES ('SvcTestAdmin', 'A', $1, $2, 'admin') RETURNING usr_id`,
		"svc-admin-"+digits, "svc-admin-"+digits).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`INSERT INTO public.tbl_user_role (usr_id, role_id) SELECT $1, role_id FROM public.tbl_role WHERE name = 'admin'`, adminID)
	actor := uint(adminID)

	school, err := services.ProposeSchool(ctx, actor, models.ProposeSchoolRequest{Name: "SvcTest Alpha " + digits, County: "047"})
	if err != nil {
		t.Fatalf("propose school: %v", err)
	}
	schoolID := school.School.SchoolID

	form := models.ApplicationForm{FirstName: "SvcTestAnn", LastName: "Mwangi", Email: "  " + strings.ToUpper(email) + " ", Phone: "07" + digits[:8],
		NationalIDNumber: " " + strings.ToLower(nid[:4]) + " " + nid[4:], LicenceNumber: strings.ToUpper(licence), SchoolID: schoolID}
	files := func() map[string]models.UploadFile {
		return map[string]models.UploadFile{
			"id_front": svcFile(jpegBytes, "front.jpg"), "id_back": svcFile(pngBytes, "back.png"),
			"licence": svcFile(pdfBytes, "licence.pdf"), "photo": svcFile(jpegBytes, "me.jpg"),
		}
	}

	// Open sign-up is closed: no apply token is 403 referral_required and stores nothing; neither does a forged one.
	if _, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: form, Files: files()}, 0); err == nil {
		t.Fatal("sign-up without an apply token accepted")
	} else if ie, ok := services.AsInstructorError(err); !ok || ie.Status != 403 || ie.Code != "referral_required" {
		t.Fatalf("no token: %v", err)
	}
	forged := form
	forged.ApplyToken = "v1.1.9999999999.deadbeef"
	if _, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: forged, Files: files()}, 0); err == nil {
		t.Fatal("forged apply token accepted")
	}
	if len(putKeys) != 0 {
		t.Fatalf("a refused token stored %d files", len(putKeys))
	}

	// A bad form stores nothing; a PDF photo is refused after three files were stored, which are removed again.
	if _, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: models.ApplicationForm{ApplyToken: referralToken(t, ctx, log, actor, form)}, Files: files()}, 0); err == nil {
		t.Fatal("empty form accepted")
	}
	if len(putKeys) != 0 {
		t.Fatalf("a refused form stored %d files", len(putKeys))
	}
	badPhoto := files()
	badPhoto["photo"] = svcFile(pdfBytes, "me.pdf")
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: withToken(t, ctx, log, actor, form), Files: badPhoto}, 0)
	if se, ok := services.AsStorageError(err); !ok || se.Status != 415 || se.Data["field"] != "photo" {
		t.Fatalf("pdf photo: %v", err)
	}
	if len(putKeys) != 3 || len(removed) != 3 {
		t.Fatalf("stored %d removed %d after a refused photo", len(putKeys), len(removed))
	}
	putKeys, removed = nil, nil

	// The sign-up.
	out, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: withToken(t, ctx, log, actor, form), Files: files()}, 0)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if out.Linked || out.UsrID != 0 || len(putKeys) != 4 {
		t.Fatalf("submit outcome %+v, %d stored", out, len(putKeys))
	}
	app, err := services.GetApplication(ctx, out.ApplicationID)
	if err != nil || app == nil {
		t.Fatalf("get application: %v", err)
	}
	if app.Email != email || app.Phone != phone || app.NationalID != nid || app.LicenceNumber != licenceStored {
		t.Errorf("stored values not normalised or not decrypted: %+v", app.Application)
	}
	if app.Status != "pending" || len(app.Files) != 4 || app.SchoolName == nil || app.NewSchool != nil {
		t.Errorf("application: %+v", app.Application)
	}
	var raw string
	conn.QueryRow(`SELECT licence_number FROM public.tbl_instructor_application WHERE app_id = $1`, app.ApplicationID).Scan(&raw)
	if raw == licenceStored || raw == "" {
		t.Error("the licence number is stored in the clear")
	}

	// A second person cannot use the licence or the email.
	other := form
	other.FirstName = "SvcTestBob"
	other.NationalIDNumber = "SVCOTHER" + digits
	other.LicenceNumber = "svc " + digits + "/"
	other.Email, other.Phone = "svcother"+digits+"@example.invalid", "07"+digits[:8]
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: withToken(t, ctx, log, actor, other), Files: files()}, 0)
	if ie, ok := services.AsInstructorError(err); !ok || ie.Code != "licence_taken" || ie.Status != 409 {
		t.Fatalf("licence clash: %v", err)
	}
	if strings.Contains(err.Error(), "SvcTestAnn") {
		t.Error("the licence error names the owner")
	}
	other.LicenceNumber = "SVC/OTHER" + digits
	_, err = services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: withToken(t, ctx, log, actor, other), Files: files()}, 0)
	if ie, ok := services.AsInstructorError(err); !ok || ie.Code != "contact_taken" || ie.Data["field"] != "phone" {
		t.Fatalf("contact clash: %v", err)
	}

	// Lists: name, exact email (any case), phone in another form, national ID, licence.
	for _, q := range []string{"SvcTestAnn", strings.ToUpper(email), "0" + phone[4:], strings.ToLower(nid), licence} {
		list, err := services.ListApplications(ctx, models.ApplicationListRequest{Q: q})
		if err != nil || list.Total != 1 {
			t.Errorf("applications q=%q: total %v err %v", q, list, err)
		}
	}
	if list, _ := services.ListApplications(ctx, models.ApplicationListRequest{Q: "x"}); list == nil || list.Total < 1 {
		t.Error("a one-character search must not filter")
	}
	if _, err := services.ListApplications(ctx, models.ApplicationListRequest{Q: strings.Repeat("a", 101)}); err == nil {
		t.Error("an over-long search was accepted")
	}
	if _, err := services.ListApplications(ctx, models.ApplicationListRequest{Status: "bogus"}); err == nil {
		t.Error("an unknown status was accepted")
	}

	// Edit: the applicant is told at the old AND the new contact, with the reason.
	log.reset()
	newEmail := "svcnew" + digits + "@example.invalid"
	reason := "Typo in the email"
	edited, err := services.EditApplication(ctx, out.ApplicationID, actor, models.EditApplicationRequest{Reason: reason, Email: &newEmail})
	if err != nil || edited.Email != newEmail || len(edited.Edits) != 1 || edited.Edits[0].Fields[0] != "email" {
		t.Fatalf("edit: %v %+v", err, edited)
	}
	if len(log.emailTo(email)) != 1 || len(log.emailTo(newEmail)) != 1 || log.smsTo(phone) != 2 {
		t.Errorf("edit notices: old %d new %d sms %d", len(log.emailTo(email)), len(log.emailTo(newEmail)), log.smsTo(phone))
	}
	if !strings.Contains(log.emailTo(newEmail)[0].body, reason) {
		t.Error("the edit notice does not carry the reason")
	}
	if _, err := services.EditApplication(ctx, out.ApplicationID, actor, models.EditApplicationRequest{Email: &newEmail}); err == nil {
		t.Error("an edit without a reason was accepted")
	}
	email = newEmail

	// Approve: the instructor exists, can read their own view and own files; others cannot.
	log.reset()
	approved, err := services.ApproveApplication(ctx, out.ApplicationID, actor)
	if err != nil || approved.Linked || approved.UsrID == 0 {
		t.Fatalf("approve: %v %+v", err, approved)
	}
	if len(log.emailTo(email)) != 1 {
		t.Error("the approval notice was not sent")
	}
	if _, err := services.ApproveApplication(ctx, out.ApplicationID, actor); err == nil {
		t.Error("approved twice")
	} else if ie, ok := services.AsInstructorError(err); !ok || ie.Code != "application_not_pending" {
		t.Errorf("second approval: %v", err)
	}
	me, err := services.GetMyInstructor(ctx, approved.UsrID)
	if err != nil || me == nil || me.Email != email || me.LicenceNumber != licenceStored || len(me.Applications) != 1 {
		t.Fatalf("my instructor: %v %+v", err, me)
	}
	fileID := app.Files[0].FileID
	link, err := services.ApplicationFileLink(ctx, out.ApplicationID, fileID, approved.UsrID)
	if err != nil || link.ExpiresInSeconds != 300 || !strings.HasPrefix(link.URL, "https://files.example.invalid/") {
		t.Fatalf("own file link: %v %+v", err, link)
	}
	if _, err := services.ApplicationFileLink(ctx, out.ApplicationID, fileID, actor); err == nil {
		t.Error("another account got the file link")
	}
	if _, err := services.ApplicationFileLink(ctx, out.ApplicationID, fileID, 0); err != nil {
		t.Errorf("staff file link: %v", err)
	}
	if list, err := services.ListInstructors(ctx, models.InstructorListRequest{Q: licence}); err != nil || list.Total != 1 {
		t.Errorf("instructor search by licence: %v %v", list, err)
	}

	// A referral for an ID that already belongs to an instructor is refused (409 already_instructor, no name given).
	if _, err := services.CreateReferral(ctx, actor, models.CreateReferralRequest{IDType: "national_id", IDNumber: nid, Email: &email}); err == nil {
		t.Fatal("a referral for an existing instructor was accepted")
	} else if ie, ok := services.AsInstructorError(err); !ok || ie.Status != 409 || ie.Code != "already_instructor" || strings.Contains(err.Error(), "SvcTestAnn") {
		t.Fatalf("already_instructor: %v", err)
	}

	// Staff add the same person again (no link, no token): the application is linked to the instructor and approved at once, adding files only.
	again := form
	again.FirstName = "SvcTestAnn"
	again.Email = email
	again.Phone = phone
	out2, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: again, Files: files()}, actor)
	if err != nil || !out2.Linked || out2.UsrID != approved.UsrID {
		t.Fatalf("second application: %v %+v", err, out2)
	}
	detail, _ := services.GetApplication(ctx, out2.ApplicationID)
	if detail == nil || len(detail.Related) != 1 || detail.Status != "approved" || detail.IDType == nil || *detail.IDType != "national_id" {
		t.Errorf("related applications: %+v", detail)
	}

	// Reject a third person with a reason.
	third := form
	third.FirstName, third.NationalIDNumber, third.LicenceNumber = "SvcTestCy", "SVCTHIRD"+digits, "SVC/THIRD"+digits
	third.Email, third.Phone = "svcthird"+digits+"@example.invalid", "07"+digits[1:9]
	out3, err := services.SubmitApplication(ctx, models.SubmitApplicationRequest{ApplicationForm: withToken(t, ctx, log, actor, third), Files: files()}, 0)
	if err != nil {
		t.Fatalf("third: %v", err)
	}
	log.reset()
	if _, err := services.RejectApplication(ctx, out3.ApplicationID, actor, models.DecisionRequest{Reason: " "}); err == nil {
		t.Error("a rejection without a reason was accepted")
	}
	if _, err := services.RejectApplication(ctx, out3.ApplicationID, actor, models.DecisionRequest{Reason: "Licence expired"}); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if len(log.emailTo(third.Email)) != 1 || !strings.Contains(log.emailTo(third.Email)[0].body, "Licence expired") {
		t.Error("the rejection notice is missing or has no reason")
	}
	if log.smsTo("+2547"+digits[1:9]) != 1 {
		t.Error("the rejection was not sent by SMS too")
	}
	assertNoIdentity(t, log.emailTo(third.Email)[0].subject+" "+log.emailTo(third.Email)[0].body, third.NationalIDNumber, third.LicenceNumber)

	// Suspend / reinstate, with notices; the instructor list follows.
	log.reset()
	if _, err := services.SuspendInstructor(ctx, approved.UsrID, actor, models.SuspendRequest{Reason: "Complaint", Source: " "}); err == nil {
		t.Error("a suspension without a source was accepted")
	}
	ins, err := services.SuspendInstructor(ctx, approved.UsrID, actor, models.SuspendRequest{Reason: "Complaint", Source: "Letter from a school"})
	if err != nil || ins.Status != "suspended" || len(log.emailTo(email)) != 1 {
		t.Fatalf("suspend: %v %+v", err, ins)
	}
	if state, _ := services.GetUserSessionState(ctx, approved.UsrID); state == nil || state.Enabled {
		t.Error("a suspended instructor can still sign in")
	}
	if _, err := services.SuspendInstructor(ctx, approved.UsrID, actor, models.SuspendRequest{Reason: "Again", Source: "x"}); err == nil {
		t.Error("suspended twice")
	}
	if _, err := services.ReinstateInstructor(ctx, approved.UsrID, actor, models.SuspendRequest{Reason: "Cleared", Source: "Ticket 1"}); err != nil {
		t.Fatalf("reinstate: %v", err)
	}
	full, err := services.GetInstructor(ctx, approved.UsrID)
	if err != nil || len(full.StatusEvents) != 2 || full.StatusEvents[0].Action != "reinstate" || len(full.Applications) != 2 {
		t.Fatalf("instructor detail: %v %+v", err, full)
	}

	// Own placement: branch, then a proposed school (the branch is cleared), recorded each time.
	branch := "Westlands"
	if _, err := services.ChangeOwnBranch(ctx, approved.UsrID, models.SetOwnBranchRequest{BranchText: &branch}); err != nil {
		t.Fatalf("own branch: %v", err)
	}
	moved, err := services.ChangeOwnSchool(ctx, approved.UsrID, models.ChangeOwnSchoolRequest{
		NewSchool: &models.NewSchoolInput{Name: "SvcTest Beta " + digits, County: "022"}})
	if err != nil || moved.BranchText != nil || moved.SchoolName != "SvcTest Beta "+digits {
		t.Fatalf("own school: %v %+v", err, moved)
	}
	if _, err := services.ChangeOwnSchool(ctx, approved.UsrID, models.ChangeOwnSchoolRequest{}); err == nil {
		t.Error("a school change without a school was accepted")
	}
	placed, err := services.ChangePlacement(ctx, approved.UsrID, actor, models.ChangePlacementRequest{Reason: "Back to Alpha", SchoolID: &schoolID})
	if err != nil || placed.SchoolID != schoolID {
		t.Fatalf("staff placement: %v %+v", err, placed)
	}
	mine, _ := services.GetMyInstructor(ctx, approved.UsrID)
	if len(mine.PlacementChanges) != 3 || mine.PlacementChanges[0].Reason == nil || mine.PlacementChanges[2].Reason != nil {
		t.Errorf("placement history: %+v", mine.PlacementChanges)
	}

	// School edit tells only the instructor who entered the school (Beta was entered by the instructor).
	betaID := uint(0)
	if sr, err := services.SearchSchools(ctx, models.SchoolSearchRequest{Q: "SvcTest Beta " + digits}); err == nil && len(sr) == 1 {
		betaID = sr[0].SchoolID
	}
	if betaID == 0 {
		t.Fatal("beta school not found")
	}
	log.reset()
	newName := "SvcTest Beta Renamed " + digits
	if _, err := services.EditSchool(ctx, betaID, actor, models.EditSchoolRequest{Reason: "Spelling", Name: &newName}); err != nil {
		t.Fatalf("edit school: %v", err)
	}
	if len(log.emailTo(email)) != 1 {
		t.Errorf("the instructor who entered the school was told %d times", len(log.emailTo(email)))
	}
	log.reset()
	alphaName := "SvcTest Alpha Edited " + digits
	if _, err := services.EditSchool(ctx, schoolID, actor, models.EditSchoolRequest{Reason: "Spelling", Name: &alphaName}); err != nil {
		t.Fatalf("edit alpha: %v", err)
	}
	if len(log.emails) != 0 {
		t.Error("a school entered by staff told someone")
	}
	if _, err := services.EditSchool(ctx, schoolID, actor, models.EditSchoolRequest{Reason: "Clash", Name: &newName, County: strPtr("022")}); err == nil {
		t.Error("renaming onto another school was accepted")
	} else if se, ok := services.AsSchoolError(err); !ok || se.Code != "school_exists" || se.Data["school_id"] != betaID {
		t.Errorf("school_exists answer: %v %+v", err, se)
	}

	// Merge Alpha (where the instructor now teaches) into Beta: the instructor moves and is told.
	log.reset()
	if err := services.MergeSchool(ctx, schoolID, betaID, actor); err != nil {
		t.Fatalf("merge: %v", err)
	}
	after, _ := services.GetInstructor(ctx, approved.UsrID)
	if after.SchoolID != betaID {
		t.Errorf("instructor school after merge: %d", after.SchoolID)
	}
	got := log.emailTo(email)
	if len(got) != 1 || !strings.Contains(got[0].body, "merged") {
		t.Fatalf("merge notice: %+v", got)
	}
	mb := got[0].subject + " " + got[0].body
	if !strings.Contains(mb, alphaName) || !strings.Contains(mb, newName) {
		t.Errorf("the merge notice does not name both schools: %q", mb)
	}
	if log.smsTo(phone) != 1 {
		t.Errorf("the merge notice was sent by SMS %d times", log.smsTo(phone))
	}
	assertNoIdentity(t, mb, nid, licenceStored, licence)

	// Staff users: a content creator, and a duplicate contact.
	staffReq := models.CreateStaffUserRequest{FirstName: "SvcTestCreator", LastName: "C", Email: "svcstaff" + digits + "@example.invalid", Phone: "+2547" + digits[1:9]}
	staff, err := services.CreateStaffUser(ctx, actor, staffReq)
	if err != nil || staff.Role != "content_creator" || staff.UsrID == 0 {
		t.Fatalf("staff user: %v %+v", err, staff)
	}
	if _, err := services.CreateStaffUser(ctx, actor, staffReq); err == nil {
		t.Error("duplicate staff contact accepted")
	} else if ie, ok := services.AsInstructorError(err); !ok || ie.Code != "contact_taken" {
		t.Errorf("duplicate staff: %v", err)
	}
	perms, _ := services.GetUserPermissions(ctx, staff.UsrID)
	if len(perms) != 19 { // 17 staff permissions plus commissions.read_own and payout_details.manage_own (R4)
		t.Errorf("a content creator holds %d permissions", len(perms))
	}
	var ie *services.InstructorError
	if _, err := services.CreateStaffUser(ctx, actor, models.CreateStaffUserRequest{FirstName: "", Email: "x", Phone: "1"}); !errors.As(err, &ie) || ie.Status != 422 {
		t.Errorf("staff user validation: %v", err)
	}
}

func strPtr(s string) *string { return &s }

// assertNoIdentity fails when a notice text contains an ID number or licence number (any case).
func assertNoIdentity(t *testing.T, text string, secrets ...string) {
	t.Helper()
	low := strings.ToLower(text)
	for _, s := range secrets {
		if s != "" && strings.Contains(low, strings.ToLower(s)) {
			t.Errorf("a notice carries an identity value: %q", s)
		}
	}
}

// referralToken creates a referral for the person of the form (as actor), reads the one-time link from the
// notice that was "sent" and verifies it, returning the apply token. Nothing real is sent.
func referralToken(t *testing.T, ctx *gin.Context, log *noticeLog, actor uint, form models.ApplicationForm) string {
	t.Helper()
	email, phone := form.Email, form.Phone
	req := models.CreateReferralRequest{IDType: "national_id", IDNumber: form.NationalIDNumber}
	if email != "" {
		req.Email = &email
	}
	if phone != "" {
		req.Phone = &phone
	}
	if email == "" && phone == "" {
		email = "svcnone@example.invalid"
		req.Email = &email
	}
	log.reset()
	if _, err := services.CreateReferral(ctx, actor, req); err != nil {
		t.Fatalf("create referral: %v", err)
	}
	link := ""
	log.mu.Lock()
	for _, e := range log.emails {
		link = e.body
	}
	log.mu.Unlock()
	i := strings.Index(link, "/apply?ref=")
	if i < 0 {
		t.Fatalf("the referral notice carries no link: %q", link)
	}
	token := strings.Fields(link[i+len("/apply?ref="):])[0]
	contact := email
	if contact == "" {
		contact = phone
	}
	res, err := services.VerifyReferral(ctx, models.VerifyReferralRequest{Token: token, Contact: contact, IDType: "national_id", IDNumber: form.NationalIDNumber})
	if err != nil {
		t.Fatalf("verify referral: %v", err)
	}
	return res.ApplyToken
}

// withToken returns the form carrying a fresh apply token for its person.
func withToken(t *testing.T, ctx *gin.Context, log *noticeLog, actor uint, form models.ApplicationForm) models.ApplicationForm {
	t.Helper()
	form.ApplyToken = referralToken(t, ctx, log, actor, form)
	return form
}
