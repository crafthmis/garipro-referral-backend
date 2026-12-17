package services

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// MaskEmail hides most of an email address: j***@example.com. It keeps the first character of the
// part before the @ and the domain.
func MaskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return "***"
	}
	local := []rune(email[:at])
	return string(local[:1]) + "***" + email[at:]
}

// MaskPhone hides the middle of a phone number: 0712***606 for +254712123606 (Kenyan numbers are
// shown in their local 07xx form); any other number keeps its first four and last three characters.
func MaskPhone(phone string) string {
	s := strings.TrimSpace(phone)
	if strings.HasPrefix(s, "+254") && len(s) == 13 {
		s = "0" + s[4:]
	}
	r := []rune(s)
	if len(r) < 8 {
		return "***"
	}
	return string(r[:4]) + "***" + string(r[len(r)-3:])
}

func maskedReferral(row models.ReferralRow) models.Referral {
	out := models.Referral{
		ReferralID: row.ReferralID, Status: row.Status, IDType: row.IDType, IDTypeName: row.IDTypeName,
		FirstName: row.FirstName, ReferrerUsrID: row.ReferrerUsrID, ReferrerName: row.ReferrerName,
		ExpiresAt: row.ExpiresAt, UsedAt: row.UsedAt, ApplicationID: row.ApplicationID, DateCreated: row.DateCreated,
	}
	if row.Email != nil && *row.Email != "" {
		m := MaskEmail(*row.Email)
		out.EmailMasked = &m
	}
	if row.Phone != nil && *row.Phone != "" {
		m := MaskPhone(*row.Phone)
		out.PhoneMasked = &m
	}
	return out
}

// getReferralRow returns one referral (decrypted contacts, not masked); nil when there is none.
func getReferralRow(ctx *gin.Context, referralID uint) (*models.ReferralRow, error) {
	var rows []models.ReferralRow
	params := []db.OrderedParam{{Name: "p_referral_id", Value: referralID}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_referral", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to get the referral: %w", MapReferralDBError(err))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// CreateReferral creates a referral for the person described by the request and sends them the
// one-time link by email and SMS. The ID is checked against the pattern of its ID type; at least one
// of email or phone is required. A referral already open for the same ID is revoked and replaced
// (replaced = true; that is also how a link is resent). The link is never returned.
func CreateReferral(ctx *gin.Context, referrerID uint, req models.CreateReferralRequest) (*models.CreateReferralResult, error) {
	var l fieldList
	idType := strings.TrimSpace(req.IDType)
	var nid string
	if idType == "" {
		l.add("id_type", "Choose an ID type")
	} else {
		v, problem, err := ValidateIdentity(ctx, idType, req.IDNumber)
		if err != nil {
			return nil, err
		}
		if problem != nil {
			field := problem.Field
			if field == "national_id_number" {
				field = "id_number" // the referral form names the number id_number
			}
			l.add(field, problem.Message)
		}
		nid = v
	}
	var email, phone string
	if req.Email != nil && strings.TrimSpace(*req.Email) != "" {
		email = checkEmail(&l, "email", *req.Email)
	}
	if req.Phone != nil && strings.TrimSpace(*req.Phone) != "" {
		phone = checkPhone(&l, "phone", *req.Phone)
	}
	if email == "" && phone == "" && len(l) == 0 {
		l.add("email", "Give an email address or a phone number")
	}
	var first any
	if req.FirstName != nil && strings.TrimSpace(*req.FirstName) != "" {
		first = checkPersonName(&l, "first_name", "first name", *req.FirstName)
	}
	if err := l.err(); err != nil {
		return nil, err
	}

	params := []db.OrderedParam{
		{Name: "p_referrer_id", Value: referrerID},
		{Name: "p_id_type_code", Value: idType},
		{Name: "p_national_id_number", Value: nid},
		{Name: "p_email", Value: nilIfEmpty(email)},
		{Name: "p_phone", Value: nilIfEmpty(phone)},
		{Name: "p_first_name", Value: first},
	}
	var id sql.NullInt64
	var expires sql.NullString
	var replaced sql.NullBool
	var token sql.NullString
	out := map[string]interface{}{"p_referral_id": &id, "p_expires_at": &expires, "p_replaced": &replaced, "p_token": &token}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_referral_create", params, out); err != nil {
		return nil, fmt.Errorf("failed to create the referral: %w", MapReferralDBError(err))
	}
	if !id.Valid || id.Int64 <= 0 {
		return nil, fmt.Errorf("failed to create the referral: the database did not return an id")
	}
	if !token.Valid || !auth.ValidReferralTokenFormat(token.String) {
		return nil, fmt.Errorf("failed to create the referral: the database did not return a link token")
	}

	referrerName := ""
	if row, err := getReferralRow(ctx, uint(id.Int64)); err == nil && row != nil && row.ReferrerName != nil {
		referrerName = *row.ReferrerName
	}
	emailSent, smsSent := SendReferralNotice(Contact{Email: email, Phone: phone}, referrerName, ReferralLink(token.String))
	return &models.CreateReferralResult{
		ReferralID: uint(id.Int64), Status: models.ReferralStatusOpen, ExpiresAt: expires.String,
		Replaced: replaced.Valid && replaced.Bool, Notified: models.ReferralNotified{Email: emailSent, SMS: smsSent},
	}, nil
}

// ListReferrals lists referrals newest first with masked contacts. referrerID 0 lists every referral
// (staff); otherwise only that referrer's own. The search q matches the referred first name or the
// referrer's name and, exactly, an email, phone or ID number.
func ListReferrals(ctx *gin.Context, referrerID uint, req models.ReferralListRequest) (*models.ReferralList, error) {
	q, err := NormalizeSearchText(req.Q)
	if err != nil {
		return nil, err
	}
	var qText, owner any
	if q != "" {
		qText = q
	}
	if referrerID != 0 {
		owner = referrerID
	}
	email, phone, nid, _ := SearchExactValues(q)
	params := []db.OrderedParam{
		{Name: "p_referrer_id", Value: owner},
		{Name: "p_status", Value: req.Status},
		{Name: "p_q", Value: qText},
		{Name: "p_q_email", Value: email},
		{Name: "p_q_phone", Value: phone},
		{Name: "p_q_national_id_number", Value: nid},
		{Name: "p_limit", Value: req.Limit}, // 0 = no limit
		{Name: "p_offset", Value: req.Offset},
	}
	var rows models.ReferralRowList
	if err := db.CallFunctionWithOptions(ctx, "fnc_list_referrals", params, &rows, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to list referrals: %w", MapReferralDBError(err))
	}
	list := &models.ReferralList{Items: make([]models.Referral, 0, len(rows.Items)), Total: rows.Total, Limit: rows.Limit, Offset: rows.Offset}
	for _, r := range rows.Items {
		list.Items = append(list.Items, maskedReferral(r))
	}
	return list, nil
}

// RevokeReferral revokes an open referral (404 referral_not_found, 409 referral_not_open) and returns it.
func RevokeReferral(ctx *gin.Context, referralID, actorID uint) (*models.Referral, error) {
	params := []db.OrderedParam{{Name: "p_referral_id", Value: referralID}, {Name: "p_actor_id", Value: actorID}}
	if err := db.CallProcedure(ctx, "spo_referral_revoke", params); err != nil {
		return nil, fmt.Errorf("failed to revoke the referral: %w", MapReferralDBError(err))
	}
	row, err := getReferralRow(ctx, referralID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, instructorError(404, "referral_not_found", instructorDBStatus["referral_not_found"].message, nil)
	}
	m := maskedReferral(*row)
	return &m, nil
}

// VerifyReferral checks a link: the token, the contact (either one the referrer entered) and the ID
// type and number together. It answers 404 link_invalid (unknown, used, expired or revoked link), 422
// referral_mismatch with attempts_left (ID alone or contact alone is a wrong try too), 423
// referral_locked (five wrong tries lock the link for good; the fifth answers locked) or the apply
// token with the values to pre-fill the sign-up. Which part was wrong is never said.
func VerifyReferral(ctx *gin.Context, req models.VerifyReferralRequest) (*models.VerifyReferralResult, error) {
	token := strings.TrimSpace(req.Token)
	if !auth.ValidReferralTokenFormat(token) {
		return nil, linkInvalid()
	}
	var email, phone any
	if v, isEmail, err := auth.NormalizeIdentifier(req.Contact); err == nil {
		if isEmail {
			email = v
		} else {
			phone = v
		}
	}
	var nid any
	if n := normaliseIdentity(req.IDNumber); n != "" {
		nid = n
	}
	var idType any
	if t := strings.TrimSpace(req.IDType); t != "" {
		idType = t
	}
	params := []db.OrderedParam{
		{Name: "p_token", Value: token},
		{Name: "p_email", Value: email},
		{Name: "p_phone", Value: phone},
		{Name: "p_id_type_code", Value: idType},
		{Name: "p_national_id_number", Value: nid},
	}
	var row models.ReferralVerifyRow
	if err := db.CallFunctionWithOptions(ctx, "fnc_referral_verify", params, &row, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to check the link: %w", MapReferralDBError(err))
	}
	switch row.Result {
	case "ok":
	case "locked":
		return nil, referralLocked()
	case "mismatch":
		return nil, referralMismatch(row.AttemptsLeft)
	default:
		return nil, linkInvalid()
	}
	apply, err := auth.IssueApplyToken(row.ReferralID, time.Now())
	if err != nil {
		return nil, fmt.Errorf("failed to issue the apply token: %w", err)
	}
	return &models.VerifyReferralResult{
		ApplyToken:       apply,
		ExpiresInSeconds: int(auth.ApplyTokenTTL().Seconds()),
		Prefill: models.ReferralPrefill{FirstName: row.FirstName, Email: row.Email, Phone: row.Phone,
			IDType: row.IDType, IDNumber: row.NationalIDNumber},
	}, nil
}
