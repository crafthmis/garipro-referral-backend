package services

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// applicationFolder is the storage folder of the application files.
const applicationFolder = "applications"

// contactsOf returns the notice contacts of an application's own email and phone.
func contactsOf(email, phone string) []Contact { return []Contact{{Email: email, Phone: phone}} }

// uniqueContacts drops the duplicate contacts (same email and phone) so nobody is told twice.
func uniqueContacts(list ...Contact) []Contact {
	seen := map[Contact]bool{}
	out := make([]Contact, 0, len(list))
	for _, c := range list {
		if c.Email == "" && c.Phone == "" {
			continue
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// SubmitApplication validates the sign-up, stores its files and records the application in one
// database transaction. Open sign-up is closed: approveBy == 0 (the public sign-up) needs the apply
// token of a verified referral (403 referral_required without a valid one); the ID type, the ID
// number and the referral's contacts then come from the referral and the referral becomes used in the
// same transaction. approveBy > 0 (staff adding an instructor, no token) approves it at once and takes
// the ID type (code, default national_id) and number from the form. The files and their rules (the
// mandatory set, formats, image-only, largest size) come from the application_documents list. When the
// database refuses, the stored files are removed again. Notices: approval is announced when approveBy > 0.
func SubmitApplication(ctx *gin.Context, req models.SubmitApplicationRequest, approveBy uint) (*models.ApplicationSubmitOutcome, error) {
	var referralID uint
	chk := ApplicationCheck{}
	if approveBy == 0 {
		id, err := auth.ParseApplyToken(req.ApplyToken, time.Now())
		if err != nil {
			if errors.Is(err, auth.ErrInvalidApplyToken) {
				return nil, referralRequired()
			}
			return nil, fmt.Errorf("failed to check the apply token: %w", err)
		}
		referralID = id
		chk.FromReferral = true
	}
	docs, err := ApplicationDocumentTypes(ctx)
	if err != nil {
		return nil, err
	}
	chk.Docs = docs
	if approveBy != 0 {
		idType := strings.TrimSpace(req.IDType)
		if idType == "" {
			idType = models.DefaultIDTypeCode
		}
		nid, problem, err := ValidateIdentity(ctx, idType, req.NationalIDNumber)
		if err != nil {
			return nil, err
		}
		chk.IDType, chk.NationalID, chk.IDProblem = idType, nid, problem
	}
	in, err := ValidateApplication(req, chk)
	if err != nil {
		return nil, err
	}

	stored := make([]*StoredFile, 0, len(docs))
	cleanup := func() {
		for _, f := range stored {
			RemoveStoredFile(ctx, f.Key)
		}
	}
	files := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		up, ok := req.Files[doc.Code]
		if !ok || up.Reader == nil || up.Size <= 0 {
			continue // an optional document without a file (the mandatory ones were checked above)
		}
		f, err := StoreFileWithRule(ctx, applicationFolder, RuleOf(doc), up.Reader, up.Size, up.Name)
		if err != nil {
			cleanup()
			if se, ok := AsStorageError(err); ok {
				return nil, withFileField(se, doc.Code)
			}
			return nil, fmt.Errorf("failed to store the %s file: %w", doc.Code, err)
		}
		stored = append(stored, f)
		files = append(files, map[string]any{"kind": doc.Code, "storage_key": f.Key, "file_name": f.FileName,
			"mime_type": f.MimeType, "size_bytes": f.Size})
	}

	var nsName, nsTown, nsCounty, nsLicence, schoolID any
	nsName, nsTown, nsCounty, nsLicence = newSchoolParams(in.NewSchool)
	if in.SchoolID != 0 {
		schoolID = in.SchoolID
	}
	var approve, referral any
	if approveBy != 0 {
		approve = approveBy
	}
	if referralID != 0 {
		referral = referralID
	}
	params := []db.OrderedParam{
		{Name: "p_first_name", Value: in.FirstName},
		{Name: "p_last_name", Value: in.LastName},
		{Name: "p_email", Value: nilIfEmpty(in.Email)},
		{Name: "p_phone", Value: nilIfEmpty(in.Phone)},
		{Name: "p_id_type_code", Value: nilIfEmpty(in.IDType)},
		{Name: "p_national_id_number", Value: nilIfEmpty(in.NationalID)},
		{Name: "p_instructor_licence_number", Value: in.LicenceNumber},
		{Name: "p_school_id", Value: schoolID},
		{Name: "p_new_school_name", Value: nsName},
		{Name: "p_new_school_town", Value: nsTown},
		{Name: "p_new_school_county", Value: nsCounty},
		{Name: "p_new_school_licence_number", Value: nsLicence},
		{Name: "p_branch_text", Value: nilIfEmpty(in.BranchText)},
		{Name: "p_files", Value: db.TypedParam{Value: files, Type: db.JSONParamType}},
		{Name: "p_approve_by", Value: approve},
		{Name: "p_referral_id", Value: referral},
	}
	var appID, usrID sql.NullInt64
	var linked sql.NullBool
	out := map[string]interface{}{"p_app_id": &appID, "p_linked": &linked, "p_usr_id": &usrID}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_instructor_application_submit", params, out); err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to submit the application: %w", MapInstructorDBError(err))
	}
	if !appID.Valid || appID.Int64 <= 0 {
		cleanup()
		return nil, fmt.Errorf("failed to submit the application: the database did not return an id")
	}
	result := &models.ApplicationSubmitOutcome{ApplicationID: uint(appID.Int64), Linked: linked.Valid && linked.Bool}
	if usrID.Valid {
		result.UsrID = uint(usrID.Int64)
		NoticeApplicationApproved(contactsOf(in.Email, in.Phone))
	}
	return result, nil
}

// withFileField names the file field in a storage error's data so the form can show it.
func withFileField(se *StorageError, kind string) error {
	if se.Data == nil {
		se.Data = map[string]any{}
	}
	se.Data["field"] = kind
	return se
}

func nilIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// ListApplications is the staff list (status pending | approved | rejected, empty = all; q searches
// the name and, exactly, the email, phone, national ID and licence number).
func ListApplications(ctx *gin.Context, req models.ApplicationListRequest) (*models.ApplicationList, error) {
	q, err := NormalizeSearchText(req.Q)
	if err != nil {
		return nil, err
	}
	var qText any
	if q != "" {
		qText = q
	}
	email, phone, nid, licence := SearchExactValues(q)
	params := []db.OrderedParam{
		{Name: "p_status", Value: req.Status},
		{Name: "p_q", Value: qText},
		{Name: "p_q_email", Value: email},
		{Name: "p_q_phone", Value: phone},
		{Name: "p_q_national_id_number", Value: nid},
		{Name: "p_q_licence_number", Value: licence},
		{Name: "p_limit", Value: req.Limit},
		{Name: "p_offset", Value: req.Offset},
	}
	var list models.ApplicationList
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_instructor_applications", params, &list, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list applications: %w", MapInstructorDBError(err))
	}
	if list.Items == nil {
		list.Items = []models.Application{}
	}
	for i := range list.Items {
		normaliseApplication(&list.Items[i])
	}
	return &list, nil
}

func normaliseApplication(a *models.Application) {
	if a.Files == nil {
		a.Files = []models.ApplicationFile{}
	}
}

// GetApplication returns one application with its edits and related applications; nil when there is none.
func GetApplication(ctx *gin.Context, appID uint) (*models.ApplicationDetail, error) {
	var rows []models.ApplicationDetail
	params := []db.OrderedParam{{Name: "p_app_id", Value: appID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_instructor_application", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to get the application: %w", MapInstructorDBError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	d := &rows[0]
	normaliseApplication(&d.Application)
	if d.Edits == nil {
		d.Edits = []models.ApplicationEdit{}
	}
	if d.Related == nil {
		d.Related = []models.ApplicationRelated{}
	}
	return d, nil
}

func applicationNotFound() error {
	return instructorError(http.StatusNotFound, "application_not_found", "Application not found", nil)
}

// EditApplication changes a pending application (reason required; the applicant is told at the old
// and the new contact). It returns the application as saved.
func EditApplication(ctx *gin.Context, appID, actorID uint, req models.EditApplicationRequest) (*models.ApplicationDetail, error) {
	before, err := GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, applicationNotFound()
	}
	var l fieldList
	reason := checkReason(&l, req.Reason)
	var first, last, email, phone, nid, licence any
	if req.FirstName != nil {
		first = checkPersonName(&l, "first_name", "first name", *req.FirstName)
	}
	if req.LastName != nil {
		last = checkPersonName(&l, "last_name", "last name", *req.LastName)
	}
	if req.Email != nil {
		email = checkEmail(&l, "email", *req.Email)
	}
	if req.Phone != nil {
		phone = checkPhone(&l, "phone", *req.Phone)
	}
	if req.NationalIDNumber != nil {
		idType := models.DefaultIDTypeCode
		if before.IDType != nil {
			idType = *before.IDType
		}
		v, problem, err := ValidateIdentity(ctx, idType, *req.NationalIDNumber)
		if err != nil {
			return nil, err
		}
		if problem != nil {
			l.add(problem.Field, problem.Message)
		}
		nid = v
	}
	if req.LicenceNumber != nil {
		licence = checkLicence(&l, "licence_number", *req.LicenceNumber)
	}
	if req.BranchText != nil {
		checkBranch(&l, *req.BranchText)
	}
	validateSchoolChoice(&l, req.SchoolID, req.NewSchool)
	if err := l.err(); err != nil {
		return nil, err
	}

	nsName, nsTown, nsCounty, nsLicence := newSchoolParams(req.NewSchool)
	params := []db.OrderedParam{
		{Name: "p_app_id", Value: appID},
		{Name: "p_actor_id", Value: actorID},
		{Name: "p_reason", Value: reason},
		{Name: "p_first_name", Value: first},
		{Name: "p_last_name", Value: last},
		{Name: "p_email", Value: email},
		{Name: "p_phone", Value: phone},
		{Name: "p_national_id_number", Value: nid},
		{Name: "p_instructor_licence_number", Value: licence},
		{Name: "p_school_id", Value: optUint(req.SchoolID)},
		{Name: "p_new_school_name", Value: nsName},
		{Name: "p_new_school_town", Value: nsTown},
		{Name: "p_new_school_county", Value: nsCounty},
		{Name: "p_new_school_licence_number", Value: nsLicence},
		{Name: "p_branch_text", Value: optString(req.BranchText)},
		{Name: "p_branch_given", Value: req.BranchText != nil},
	}
	if err := db.CallProcedure(ctx, "spo_instructor_application_edit", params); err != nil {
		return nil, fmt.Errorf("failed to edit the application: %w", MapInstructorDBError(err))
	}
	after, err := GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	if after != nil {
		NoticeApplicationEdited(uniqueContacts(
			Contact{Email: before.Email, Phone: before.Phone}, Contact{Email: after.Email, Phone: after.Phone}), reason)
	}
	return after, nil
}

// ApproveApplication approves a pending application. The applicant is told (also at the account's
// contact when the application was linked to an existing instructor).
func ApproveApplication(ctx *gin.Context, appID, actorID uint) (*models.ApproveApplicationResult, error) {
	app, err := GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, applicationNotFound()
	}
	var usrID sql.NullInt64
	var linked sql.NullBool
	params := []db.OrderedParam{{Name: "p_app_id", Value: appID}, {Name: "p_actor_id", Value: actorID}}
	out := map[string]interface{}{"p_usr_id": &usrID, "p_linked": &linked}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_instructor_application_approve", params, out); err != nil {
		return nil, fmt.Errorf("failed to approve the application: %w", MapInstructorDBError(err))
	}
	if !usrID.Valid || usrID.Int64 <= 0 {
		return nil, fmt.Errorf("failed to approve the application: the database did not return the account")
	}
	contacts := []Contact{{Email: app.Email, Phone: app.Phone}}
	isLinked := linked.Valid && linked.Bool
	if isLinked {
		if ins, err := getInstructorOnly(ctx, uint(usrID.Int64)); err == nil && ins != nil {
			contacts = append(contacts, Contact{Email: ins.Email, Phone: ins.Phone})
		}
	}
	NoticeApplicationApproved(uniqueContacts(contacts...))
	return &models.ApproveApplicationResult{ApplicationID: appID, Status: models.ApplicationStatusApproved,
		UsrID: uint(usrID.Int64), Linked: isLinked}, nil
}

// RejectApplication rejects a pending application with a reason; the applicant is told.
func RejectApplication(ctx *gin.Context, appID, actorID uint, req models.DecisionRequest) (*models.RejectApplicationResult, error) {
	reason, err := ValidateReasonOnly(req.Reason)
	if err != nil {
		return nil, err
	}
	app, err := GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, applicationNotFound()
	}
	params := []db.OrderedParam{{Name: "p_app_id", Value: appID}, {Name: "p_actor_id", Value: actorID}, {Name: "p_reason", Value: reason}}
	if err := db.CallProcedure(ctx, "spo_instructor_application_reject", params); err != nil {
		return nil, fmt.Errorf("failed to reject the application: %w", MapInstructorDBError(err))
	}
	NoticeApplicationRejected(contactsOf(app.Email, app.Phone), reason)
	return &models.RejectApplicationResult{ApplicationID: appID, Status: models.ApplicationStatusRejected}, nil
}

type applicationFileRow struct {
	FileID     uint   `json:"file_id"`
	StorageKey string `json:"storage_key"`
	FileName   string `json:"file_name"`
}

// ApplicationFileLink returns a signed 5-minute link to one file of an application. usrID 0 is staff
// (any application); otherwise only an application linked to that instructor account. The storage key
// never leaves this function.
func ApplicationFileLink(ctx *gin.Context, appID, fileID, usrID uint) (*models.FileLink, error) {
	var rows []applicationFileRow
	var owner any
	if usrID != 0 {
		owner = usrID
	}
	params := []db.OrderedParam{{Name: "p_app_id", Value: appID}, {Name: "p_file_id", Value: fileID}, {Name: "p_usr_id", Value: owner}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_application_file", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to find the file: %w", MapInstructorDBError(err))
	}
	if len(rows) == 0 {
		return nil, instructorError(http.StatusNotFound, "file_not_found", "File not found", nil)
	}
	url, err := PresignObject(ctx, rows[0].StorageKey, rows[0].FileName, 0)
	if err != nil {
		mapped := MapStorageError(err)
		if _, ok := AsStorageError(mapped); ok {
			return nil, mapped
		}
		return nil, fmt.Errorf("failed to sign the file link: %w", storageUnavailableWrap(err))
	}
	return &models.FileLink{URL: url, ExpiresInSeconds: fileLinkSeconds}, nil
}
