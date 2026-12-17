package services

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

func instructorNotFound() error {
	return instructorError(http.StatusNotFound, "instructor_not_found", "Instructor not found", nil)
}

func normaliseInstructorApplications(list []models.Application) []models.Application {
	if list == nil {
		return []models.Application{}
	}
	for i := range list {
		normaliseApplication(&list[i])
	}
	return list
}

// ListInstructors is the staff list (status active | suspended, empty = all; q as ListApplications).
func ListInstructors(ctx *gin.Context, req models.InstructorListRequest) (*models.InstructorList, error) {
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
	var list models.InstructorList
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_instructors", params, &list, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list instructors: %w", MapInstructorDBError(err))
	}
	if list.Items == nil {
		list.Items = []models.Instructor{}
	}
	return &list, nil
}

// GetInstructor returns one instructor with applications, status events and placement changes; nil
// when there is none.
func GetInstructor(ctx *gin.Context, usrID uint) (*models.InstructorDetail, error) {
	var rows []models.InstructorDetail
	params := []db.OrderedParam{{Name: "p_usr_id", Value: usrID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_instructor", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to get the instructor: %w", MapInstructorDBError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	d := &rows[0]
	d.Applications = normaliseInstructorApplications(d.Applications)
	if d.StatusEvents == nil {
		d.StatusEvents = []models.InstructorStatusEvent{}
	}
	if d.PlacementChanges == nil {
		d.PlacementChanges = []models.PlacementChange{}
	}
	return d, nil
}

// getInstructorOnly returns just the Instructor part (nil when there is none).
func getInstructorOnly(ctx *gin.Context, usrID uint) (*models.Instructor, error) {
	d, err := GetInstructor(ctx, usrID)
	if err != nil || d == nil {
		return nil, err
	}
	return &d.Instructor, nil
}

// GetMyInstructor returns the signed-in instructor's own profile; nil when the account has none.
func GetMyInstructor(ctx *gin.Context, usrID uint) (*models.MyInstructor, error) {
	var rows []models.MyInstructor
	params := []db.OrderedParam{{Name: "p_usr_id", Value: usrID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_my_instructor", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to get your instructor profile: %w", MapInstructorDBError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	m := &rows[0]
	m.Applications = normaliseInstructorApplications(m.Applications)
	if m.PlacementChanges == nil {
		m.PlacementChanges = []models.PlacementChange{}
	}
	return m, nil
}

func decisionCall(ctx *gin.Context, proc string, usrID, actorID uint, req models.SuspendRequest) (string, error) {
	var l fieldList
	reason := checkReason(&l, req.Reason)
	source := req.Source
	switch n := len([]rune(trimmed(source))); {
	case n == 0:
		l.add("source", "Give the source of the decision")
	case n > SourceMax:
		l.add("source", "The source is too long (300 characters at most)")
	}
	if err := l.err(); err != nil {
		return "", err
	}
	params := []db.OrderedParam{{Name: "p_usr_id", Value: usrID}, {Name: "p_actor_id", Value: actorID},
		{Name: "p_reason", Value: reason}, {Name: "p_source", Value: trimmed(source)}}
	if err := db.CallProcedure(ctx, proc, params); err != nil {
		return "", MapInstructorDBError(err)
	}
	return reason, nil
}

// SuspendInstructor suspends an instructor (reason and source required); the instructor is told.
func SuspendInstructor(ctx *gin.Context, usrID, actorID uint, req models.SuspendRequest) (*models.Instructor, error) {
	reason, err := decisionCall(ctx, "spo_instructor_suspend", usrID, actorID, req)
	if err != nil {
		return nil, fmt.Errorf("failed to suspend the instructor: %w", err)
	}
	ins, err := getInstructorOnly(ctx, usrID)
	if err != nil || ins == nil {
		return ins, err
	}
	NoticeInstructorSuspended(contactsOf(ins.Email, ins.Phone), reason)
	return ins, nil
}

// ReinstateInstructor reinstates a suspended instructor; the instructor is told.
func ReinstateInstructor(ctx *gin.Context, usrID, actorID uint, req models.SuspendRequest) (*models.Instructor, error) {
	if _, err := decisionCall(ctx, "spo_instructor_reinstate", usrID, actorID, req); err != nil {
		return nil, fmt.Errorf("failed to reinstate the instructor: %w", err)
	}
	ins, err := getInstructorOnly(ctx, usrID)
	if err != nil || ins == nil {
		return ins, err
	}
	NoticeInstructorReinstated(contactsOf(ins.Email, ins.Phone))
	return ins, nil
}

func changeSchoolCall(ctx *gin.Context, usrID, actorID uint, reason any, schoolID *uint, ns *models.NewSchoolInput, branch *string) error {
	nsName, nsTown, nsCounty, nsLicence := newSchoolParams(ns)
	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: usrID},
		{Name: "p_actor_id", Value: actorID},
		{Name: "p_reason", Value: reason},
		{Name: "p_school_id", Value: optUint(schoolID)},
		{Name: "p_new_school_name", Value: nsName},
		{Name: "p_new_school_town", Value: nsTown},
		{Name: "p_new_school_county", Value: nsCounty},
		{Name: "p_new_school_licence_number", Value: nsLicence},
		{Name: "p_branch_text", Value: optString(branch)},
		{Name: "p_branch_given", Value: branch != nil},
	}
	if err := db.CallProcedure(ctx, "spo_instructor_change_school", params); err != nil {
		return MapInstructorDBError(err)
	}
	return nil
}

// ChangePlacement is the staff change of an instructor's school and/or branch (reason required). It
// takes effect at once and is recorded. The branch is cleared when the school changes unless given.
func ChangePlacement(ctx *gin.Context, usrID, actorID uint, req models.ChangePlacementRequest) (*models.Instructor, error) {
	var l fieldList
	reason := checkReason(&l, req.Reason)
	validateSchoolChoice(&l, req.SchoolID, req.NewSchool)
	if req.BranchText != nil {
		checkBranch(&l, *req.BranchText)
	}
	if req.SchoolID == nil && req.NewSchool == nil && req.BranchText == nil {
		l.add("school_id", "Choose a school or give a branch")
	}
	if err := l.err(); err != nil {
		return nil, err
	}
	if err := changeSchoolCall(ctx, usrID, actorID, reason, req.SchoolID, req.NewSchool, req.BranchText); err != nil {
		return nil, fmt.Errorf("failed to change the placement: %w", err)
	}
	return instructorAfter(ctx, usrID)
}

// ChangeOwnSchool is the instructor's own school change (no reason; the branch is cleared unless given).
func ChangeOwnSchool(ctx *gin.Context, usrID uint, req models.ChangeOwnSchoolRequest) (*models.Instructor, error) {
	var l fieldList
	validateSchoolChoice(&l, req.SchoolID, req.NewSchool)
	if req.SchoolID == nil && req.NewSchool == nil {
		l.add("school_id", "Choose your school or add it")
	}
	if req.BranchText != nil {
		checkBranch(&l, *req.BranchText)
	}
	if err := l.err(); err != nil {
		return nil, err
	}
	if err := changeSchoolCall(ctx, usrID, usrID, nil, req.SchoolID, req.NewSchool, req.BranchText); err != nil {
		return nil, fmt.Errorf("failed to change your school: %w", err)
	}
	return instructorAfter(ctx, usrID)
}

// ChangeOwnBranch sets or clears the instructor's own free-text branch.
func ChangeOwnBranch(ctx *gin.Context, usrID uint, req models.SetOwnBranchRequest) (*models.Instructor, error) {
	var l fieldList
	var branch any
	if req.BranchText != nil {
		if v := checkBranch(&l, *req.BranchText); v != "" {
			branch = v
		}
	}
	if err := l.err(); err != nil {
		return nil, err
	}
	params := []db.OrderedParam{{Name: "p_usr_id", Value: usrID}, {Name: "p_actor_id", Value: usrID}, {Name: "p_branch_text", Value: branch}}
	if err := db.CallProcedure(ctx, "spo_instructor_set_branch", params); err != nil {
		return nil, fmt.Errorf("failed to change your branch: %w", MapInstructorDBError(err))
	}
	return instructorAfter(ctx, usrID)
}

func instructorAfter(ctx *gin.Context, usrID uint) (*models.Instructor, error) {
	ins, err := getInstructorOnly(ctx, usrID)
	if err != nil {
		return nil, err
	}
	if ins == nil {
		return nil, instructorNotFound()
	}
	return ins, nil
}

// InstructorOrNotFound returns the instructor or a 404 InstructorError (used by the controllers).
func InstructorOrNotFound(ctx *gin.Context, usrID uint) (*models.InstructorDetail, error) {
	d, err := GetInstructor(ctx, usrID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, instructorNotFound()
	}
	return d, nil
}

// ApplicationOrNotFound returns the application or a 404 InstructorError (used by the controllers).
func ApplicationOrNotFound(ctx *gin.Context, appID uint) (*models.ApplicationDetail, error) {
	d, err := GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, applicationNotFound()
	}
	return d, nil
}
