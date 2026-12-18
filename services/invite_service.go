package services

import (
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/config"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Settings of the invites, read when used (a missing or non-positive value uses the default).
const (
	envInviteExpiryDays = "INVITE_EXPIRY_DAYS"
	envInviteDailyMax   = "INVITE_DAILY_MAX"

	defaultInviteExpiryDays = 7
	defaultInviteDailyMax   = 30

	inviteNameMin = 2
	inviteNameMax = 100
)

var inviteStatuses = map[string]bool{
	models.InviteStatusActive: true, models.InviteStatusUsed: true,
	models.InviteStatusExpired: true, models.InviteStatusCancelled: true,
}

// InviteLink is the link of an invite code: {APP_BASE_URL}/register?invite=<code>.
func InviteLink(code string) string { return AppBaseURL() + "/register?invite=" + code }

// sendInviteSMS texts the link to the student. Best effort: a failure is logged with the invite id only
// (never the number, the code or the link) and never returned.
func sendInviteSMS(inviteID int64, phone, link string, days int) {
	text := fmt.Sprintf("GariPro: you are invited to register for your driving course. Open this link to start (it lasts %d days): %s", days, link)
	if err := noticeSender.SMS(phone, text); err != nil {
		log.Printf("[invite] sms for invite %d not sent: %v", inviteID, err)
	}
}

// CreateInvite invites one student for one licence category. The code is made here and only its hash is
// stored; the link goes to the student by SMS (a failed SMS never fails the creation) and is returned once to the
// instructor. Reasons: 403 not_eligible, 422 category_invalid / self_invite, 409 already_owned / invite_exists,
// 429 daily_limit, 422 validation_failed with data.fields.
func CreateInvite(ctx *gin.Context, instructorID uint, req models.CreateInviteRequest) (*models.CreateInviteResult, error) {
	var l fieldList
	name := strings.TrimSpace(req.StudentName)
	if n := utf8.RuneCountInString(name); n < inviteNameMin || n > inviteNameMax {
		l.add("student_name", "The name must be 2 to 100 characters")
	}
	phone := checkPhone(&l, "phone", req.Phone)
	category := strings.ToLower(strings.TrimSpace(req.CategoryCode))
	if category == "" {
		l.add("category_code", "Choose a licence category")
	}
	if err := l.err(); err != nil {
		return nil, err
	}

	code, err := auth.GenerateInviteCode()
	if err != nil {
		return nil, err
	}
	days := config.EnvInt(envInviteExpiryDays, defaultInviteExpiryDays)
	params := []db.OrderedParam{
		{Name: "p_instructor_usr_id", Value: int64(instructorID)},
		{Name: "p_student_name", Value: name},
		{Name: "p_student_phone", Value: phone},
		{Name: "p_category_code", Value: category},
		{Name: "p_code_hash", Value: auth.HashInviteCode(code)},
		{Name: "p_expiry_days", Value: days},
		{Name: "p_daily_max", Value: config.EnvInt(envInviteDailyMax, defaultInviteDailyMax)},
	}
	var row models.InviteCreateRow
	if err := callJSONResultProcedure(ctx, "spo_invite_create", params, &row); err != nil {
		return nil, fmt.Errorf("failed to create the invite: %w", MapInstructorDBError(err))
	}
	if !row.OK {
		switch row.Reason {
		case "not_eligible":
			return nil, inviteNotEligible()
		case "category_invalid":
			return nil, inviteCategoryInvalid()
		case "self_invite":
			return nil, inviteSelfInvite()
		case "already_owned":
			return nil, inviteAlreadyOwned()
		case "invite_exists":
			return nil, inviteExists()
		case "daily_limit":
			return nil, inviteDailyLimit()
		}
		return nil, fmt.Errorf("failed to create the invite: unexpected answer %q", row.Reason)
	}
	if row.InviteID <= 0 {
		return nil, fmt.Errorf("failed to create the invite: the database did not return an id")
	}

	link := InviteLink(code)
	sendInviteSMS(row.InviteID, phone, link, days)
	return &models.CreateInviteResult{InviteID: row.InviteID, Link: link, ExpiresAt: row.ExpiresAt}, nil
}

// maskedInvite hides the phone of an invite row (the database function returns it decrypted).
func maskedInvite(r models.InviteRow) models.Invite {
	out := models.Invite{
		InviteID: r.InviteID, InstructorID: r.InstructorID, InstructorName: r.InstructorName,
		StudentName: r.StudentName, CategoryCode: r.CategoryCode, CategoryLabel: r.CategoryLabel,
		Status: r.Status, ExpiresAt: r.ExpiresAt, UsedAt: r.UsedAt, PurchaseID: r.PurchaseID, DateCreated: r.DateCreated,
	}
	if r.StudentPhone != "" {
		out.StudentPhoneMasked = MaskPhone(r.StudentPhone)
	}
	return out
}

func inviteList(rows []models.InviteRow) *models.InviteList {
	list := &models.InviteList{Invites: make([]models.Invite, 0, len(rows))}
	for _, r := range rows {
		list.Invites = append(list.Invites, maskedInvite(r))
	}
	list.Count = len(list.Invites)
	return list
}

// inviteStatusFilter normalises the status query; an unknown status is a 422 on the status field.
func inviteStatusFilter(status string) (any, error) {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return nil, nil
	}
	if !inviteStatuses[s] {
		return nil, singleFieldError("status", "Status must be active, used, expired or cancelled")
	}
	return s, nil
}

// GetMyInvites lists the signed-in instructor's own invites, newest first, with masked phones.
func GetMyInvites(ctx *gin.Context, instructorID uint, req models.InviteListRequest) (*models.InviteList, error) {
	status, err := inviteStatusFilter(req.Status)
	if err != nil {
		return nil, err
	}
	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: int64(instructorID)},
		{Name: "p_status", Value: status},
		{Name: "p_limit", Value: pageLimit(req.Limit)},
		{Name: "p_offset", Value: pageOffset(req.Offset)},
	}
	var rows []models.InviteRow
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_my_invites", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list your invites: %w", err)
	}
	return inviteList(rows), nil
}

// GetInvites lists every invite (staff), filtered by status and instructor, with masked phones.
func GetInvites(ctx *gin.Context, req models.InviteListRequest) (*models.InviteList, error) {
	status, err := inviteStatusFilter(req.Status)
	if err != nil {
		return nil, err
	}
	var instructor any
	if req.InstructorID > 0 {
		instructor = req.InstructorID
	}
	params := []db.OrderedParam{
		{Name: "p_status", Value: status},
		{Name: "p_instructor_id", Value: instructor},
		{Name: "p_limit", Value: pageLimit(req.Limit)},
		{Name: "p_offset", Value: pageOffset(req.Offset)},
	}
	var rows []models.InviteRow
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_invites", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list invites: %w", err)
	}
	return inviteList(rows), nil
}

// CancelInvite cancels the instructor's own active invite (frees the phone). 404 invite_not_found (also for
// another instructor's invite), 409 invite_not_active.
func CancelInvite(ctx *gin.Context, inviteID int64, instructorID uint) (*models.CancelInviteResult, error) {
	params := []db.OrderedParam{
		{Name: "p_invite_id", Value: inviteID},
		{Name: "p_instructor_usr_id", Value: int64(instructorID)},
	}
	var row models.InviteCancelRow
	if err := callJSONResultProcedure(ctx, "spo_invite_cancel", params, &row); err != nil {
		return nil, fmt.Errorf("failed to cancel the invite: %w", MapInstructorDBError(err))
	}
	if !row.OK {
		switch row.Reason {
		case "not_found":
			return nil, inviteNotFound()
		case "not_active":
			return nil, inviteNotActive()
		}
		return nil, fmt.Errorf("failed to cancel the invite: unexpected answer %q", row.Reason)
	}
	return &models.CancelInviteResult{InviteID: inviteID, Status: models.InviteStatusCancelled}, nil
}

// VerifyInvite checks a code (public). The input is trimmed and upper-cased, then only its hash is looked up.
// Every failure (malformed, unknown, used, cancelled or expired) is the same 404 invite_invalid; the phone is
// never returned.
func VerifyInvite(ctx *gin.Context, req models.VerifyInviteRequest) (*models.VerifyInviteResult, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if !auth.ValidInviteCodeFormat(code) {
		return nil, inviteInvalid()
	}
	var out models.VerifyInviteResult
	found, err := scalarJSON(ctx, "fnc_invite_verify", []db.OrderedParam{{Name: "p_code_hash", Value: auth.HashInviteCode(code)}}, &out)
	if err != nil {
		return nil, fmt.Errorf("failed to check the invite: %w", err)
	}
	if !found {
		return nil, inviteInvalid()
	}
	return &out, nil
}
