package services

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Length limits, the same as the columns and the procedures.
const (
	SchoolNameMax    = 150
	SchoolTownMax    = 100
	SchoolLicenceMax = 50
)

var jsonOption = db.ResponseOption{ReturnType: db.ReturnTypeJSON}

// SchoolFieldError names one bad field of a school form.
type SchoolFieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidateSchoolInput checks a school or branch form before the database does (the procedures repeat
// the rules). A branch has no licence number: pass "". It returns a 422 SchoolError whose
// data.fields lists every problem, or nil. Values are checked after trimming.
func ValidateSchoolInput(name, town, county, licence string) error {
	var fields []SchoolFieldError
	add := func(field, msg string) { fields = append(fields, SchoolFieldError{field, msg}) }
	name, town, county, licence = strings.TrimSpace(name), strings.TrimSpace(town), strings.TrimSpace(county), strings.TrimSpace(licence)
	switch {
	case name == "":
		add("name", "The name is required")
	case utf8.RuneCountInString(name) > SchoolNameMax:
		add("name", "The name is too long (150 characters at most)")
	case !hasLetterOrDigit(name):
		add("name", "The name must contain letters or digits")
	}
	if county == "" {
		add("county", "The county is required")
	}
	if utf8.RuneCountInString(town) > SchoolTownMax {
		add("town", "The town is too long (100 characters at most)")
	}
	if utf8.RuneCountInString(licence) > SchoolLicenceMax {
		add("licence_number", "The licence number is too long (50 characters at most)")
	}
	if len(fields) == 0 {
		return nil
	}
	return schoolError(http.StatusUnprocessableEntity, "validation_failed", "The form needs a change", map[string]any{"fields": fields})
}

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127 {
			return true
		}
	}
	return false
}

// SearchSchools is the public fuzzy search (merged schools never appear; at most 50).
func SearchSchools(ctx context.Context, req models.SchoolSearchRequest) ([]models.School, error) {
	if utf8.RuneCountInString(strings.TrimSpace(req.Q)) > SchoolNameMax {
		return nil, schoolError(http.StatusUnprocessableEntity, "validation_failed", "The search text is too long",
			map[string]any{"fields": []SchoolFieldError{{"q", "The search text is too long"}}})
	}
	schools := []models.School{}
	params := []db.OrderedParam{
		{Name: "p_q", Value: req.Q},
		{Name: "p_county", Value: req.County},
		{Name: "p_limit", Value: req.Limit},
	}
	if err := db.CallFunctionWithOptions(ctx, "fnc_school_search", params, &schools, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to search schools: %w", MapSchoolDBError(err))
	}
	return schools, nil
}

// GetSchool returns one school with its live branches; nil when there is no such school.
func GetSchool(ctx context.Context, schoolID uint) (*models.SchoolDetail, error) {
	var rows []models.SchoolDetail
	params := []db.OrderedParam{{Name: "p_school_id", Value: schoolID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_school", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to get school: %w", MapSchoolDBError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if rows[0].Branches == nil {
		rows[0].Branches = []models.SchoolBranch{}
	}
	return &rows[0], nil
}

// ListSchoolBranches returns the live branches of a school; (nil, nil) when the school does not exist.
func ListSchoolBranches(ctx context.Context, schoolID uint) ([]models.SchoolBranch, error) {
	school, err := GetSchool(ctx, schoolID)
	if err != nil || school == nil {
		return nil, err
	}
	return school.Branches, nil
}

// ProposeSchool adds a missing school (unverified, usable at once) or returns the matching one.
func ProposeSchool(ctx context.Context, actorID uint, req models.ProposeSchoolRequest) (*models.SchoolProposeResult, error) {
	if err := ValidateSchoolInput(req.Name, req.Town, req.County, req.LicenceNumber); err != nil {
		return nil, err
	}
	var schoolID int
	var existing bool
	params := []db.OrderedParam{
		{Name: "p_name", Value: req.Name},
		{Name: "p_town", Value: req.Town},
		{Name: "p_county", Value: req.County},
		{Name: "p_licence_number", Value: req.LicenceNumber},
		{Name: "p_actor_id", Value: actorID},
	}
	out := map[string]interface{}{"p_school_id": &schoolID, "p_existing": &existing}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_school_propose", params, out); err != nil {
		return nil, fmt.Errorf("failed to propose school: %w", MapSchoolDBError(err))
	}
	if schoolID <= 0 {
		return nil, fmt.Errorf("failed to propose school: the database did not return an id")
	}
	detail, err := GetSchool(ctx, uint(schoolID))
	if err != nil {
		return nil, err
	}
	result := &models.SchoolProposeResult{Existing: existing}
	if detail != nil {
		result.School = &detail.School
	}
	return result, nil
}

// ProposeSchoolBranch adds a missing branch to a school or returns the matching one.
func ProposeSchoolBranch(ctx context.Context, schoolID, actorID uint, req models.ProposeSchoolBranchRequest) (*models.SchoolProposeResult, error) {
	if err := ValidateSchoolInput(req.Name, req.Town, req.County, ""); err != nil {
		return nil, err
	}
	var branchID int
	var existing bool
	params := []db.OrderedParam{
		{Name: "p_school_id", Value: schoolID},
		{Name: "p_name", Value: req.Name},
		{Name: "p_town", Value: req.Town},
		{Name: "p_county", Value: req.County},
		{Name: "p_actor_id", Value: actorID},
	}
	out := map[string]interface{}{"p_branch_id": &branchID, "p_existing": &existing}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_school_branch_propose", params, out); err != nil {
		return nil, fmt.Errorf("failed to propose branch: %w", MapSchoolDBError(err))
	}
	if branchID <= 0 {
		return nil, fmt.Errorf("failed to propose branch: the database did not return an id")
	}
	branches, err := ListSchoolBranches(ctx, schoolID)
	if err != nil {
		return nil, err
	}
	result := &models.SchoolProposeResult{Existing: existing}
	for i := range branches {
		if branches[i].BranchID == uint(branchID) {
			result.Branch = &branches[i]
		}
	}
	return result, nil
}

// ListSchoolsForReview is the staff list (status unverified | verified | merged, empty = all).
func ListSchoolsForReview(ctx context.Context, req models.SchoolReviewRequest) (*models.SchoolReviewList, error) {
	var list models.SchoolReviewList
	params := []db.OrderedParam{{Name: "p_status", Value: req.Status}, {Name: "p_limit", Value: req.Limit}, {Name: "p_offset", Value: req.Offset}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_schools_for_review", params, &list, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list schools: %w", MapSchoolDBError(err))
	}
	if list.Items == nil {
		list.Items = []models.School{}
	}
	return &list, nil
}

// ListBranchesForReview is the staff list of branches.
func ListBranchesForReview(ctx context.Context, req models.SchoolReviewRequest) (*models.SchoolBranchReviewList, error) {
	var list models.SchoolBranchReviewList
	params := []db.OrderedParam{{Name: "p_status", Value: req.Status}, {Name: "p_limit", Value: req.Limit}, {Name: "p_offset", Value: req.Offset}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_branches_for_review", params, &list, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list branches: %w", MapSchoolDBError(err))
	}
	if list.Items == nil {
		list.Items = []models.SchoolBranch{}
	}
	return &list, nil
}

// VerifySchool marks a school verified.
func VerifySchool(ctx context.Context, schoolID, actorID uint) error {
	params := []db.OrderedParam{{Name: "p_school_id", Value: schoolID}, {Name: "p_actor_id", Value: actorID}}
	if err := db.CallProcedure(ctx, "spo_school_verify", params); err != nil {
		return fmt.Errorf("failed to verify school: %w", MapSchoolDBError(err))
	}
	return nil
}

// VerifySchoolBranch marks a branch verified.
func VerifySchoolBranch(ctx context.Context, branchID, actorID uint) error {
	params := []db.OrderedParam{{Name: "p_branch_id", Value: branchID}, {Name: "p_actor_id", Value: actorID}}
	if err := db.CallProcedure(ctx, "spo_school_branch_verify", params); err != nil {
		return fmt.Errorf("failed to verify branch: %w", MapSchoolDBError(err))
	}
	return nil
}

// schoolProposer returns who entered a school; nil when the school or the user is gone.
func schoolProposer(ctx context.Context, schoolID uint) (*models.SchoolProposer, error) {
	var rows []models.SchoolProposer
	params := []db.OrderedParam{{Name: "p_school_id", Value: schoolID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_school_proposer", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to read who entered the school: %w", MapSchoolDBError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// schoolInstructorContacts returns the contacts of every instructor placed at a school.
func schoolInstructorContacts(ctx context.Context, schoolID uint) ([]Contact, error) {
	var rows []models.UserContact
	params := []db.OrderedParam{{Name: "p_school_id", Value: schoolID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_school_instructor_contacts", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to read the instructors of the school: %w", MapSchoolDBError(err))
	}
	contacts := make([]Contact, 0, len(rows))
	for _, r := range rows {
		contacts = append(contacts, Contact{Email: r.Email, Phone: r.Phone})
	}
	return contacts, nil
}

// ValidateSchoolEdit checks a school edit (reason 1-500; each given field as in ValidateSchoolInput).
// Nothing given is "nothing to change" at the database (422 no_change).
func ValidateSchoolEdit(req models.EditSchoolRequest) error {
	var fields []SchoolFieldError
	add := func(field, msg string) { fields = append(fields, SchoolFieldError{field, msg}) }
	reason := strings.TrimSpace(req.Reason)
	switch {
	case reason == "":
		add("reason", "Give a reason")
	case utf8.RuneCountInString(reason) > 500:
		add("reason", "The reason is too long (500 characters at most)")
	}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		switch {
		case n == "":
			add("name", "The name is required")
		case utf8.RuneCountInString(n) > SchoolNameMax:
			add("name", "The name is too long (150 characters at most)")
		case !hasLetterOrDigit(n):
			add("name", "The name must contain letters or digits")
		}
	}
	if req.County != nil {
		c := strings.TrimSpace(*req.County)
		if c == "" {
			add("county", "The county is required")
		}
	}
	if req.Town != nil && utf8.RuneCountInString(strings.TrimSpace(*req.Town)) > SchoolTownMax {
		add("town", "The town is too long (100 characters at most)")
	}
	if req.LicenceNumber != nil && utf8.RuneCountInString(strings.TrimSpace(*req.LicenceNumber)) > SchoolLicenceMax {
		add("licence_number", "The licence number is too long (50 characters at most)")
	}
	if len(fields) == 0 {
		return nil
	}
	return schoolError(http.StatusUnprocessableEntity, "validation_failed", "The form needs a change", map[string]any{"fields": fields})
}

// EditSchool changes a school (reason required, recorded). Only the instructor who entered the school
// is told; a school entered by staff tells nobody. It returns the school as saved.
func EditSchool(ctx context.Context, schoolID, actorID uint, req models.EditSchoolRequest) (*models.SchoolDetail, error) {
	if err := ValidateSchoolEdit(req); err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(req.Reason)
	proposer, err := schoolProposer(ctx, schoolID)
	if err != nil {
		return nil, err
	}
	params := []db.OrderedParam{
		{Name: "p_school_id", Value: schoolID},
		{Name: "p_actor_id", Value: actorID},
		{Name: "p_reason", Value: reason},
		{Name: "p_name", Value: optString(req.Name)},
		{Name: "p_town", Value: optString(req.Town)},
		{Name: "p_county", Value: optString(req.County)},
		{Name: "p_licence_number", Value: optString(req.LicenceNumber)},
	}
	if err := db.CallProcedure(ctx, "spo_school_edit", params); err != nil {
		return nil, fmt.Errorf("failed to edit the school: %w", MapSchoolDBError(err))
	}
	detail, err := GetSchool(ctx, schoolID)
	if err != nil {
		return nil, err
	}
	if detail != nil && proposer != nil && proposer.Role == models.RoleInstructor {
		NoticeSchoolEdited(contactsOf(proposer.Email, proposer.Phone), detail.Name, reason)
	}
	return detail, nil
}

// MergeSchool folds fromID into intoID in one database transaction. The instructors of the source
// school are read before the merge (it moves them) and told afterwards.
func MergeSchool(ctx context.Context, fromID, intoID, actorID uint) error {
	if fromID == 0 || intoID == 0 {
		return schoolError(http.StatusUnprocessableEntity, "validation_failed", "into_school_id is required",
			map[string]any{"fields": []SchoolFieldError{{"into_school_id", "Choose the school to merge into"}}})
	}
	from, err := GetSchool(ctx, fromID)
	if err != nil {
		return err
	}
	into, err := GetSchool(ctx, intoID)
	if err != nil {
		return err
	}
	var contacts []Contact
	if from != nil && from.Status != models.SchoolStatusMerged {
		if contacts, err = schoolInstructorContacts(ctx, fromID); err != nil {
			return err
		}
	}
	params := []db.OrderedParam{{Name: "p_from_id", Value: fromID}, {Name: "p_into_id", Value: intoID}, {Name: "p_actor_id", Value: actorID}}
	if err := db.CallProcedure(ctx, "spo_school_merge", params); err != nil {
		return fmt.Errorf("failed to merge schools: %w", MapSchoolDBError(err))
	}
	if from != nil && into != nil && len(contacts) > 0 {
		NoticeSchoolMerged(uniqueContacts(contacts...), from.Name, into.Name)
	}
	return nil
}
