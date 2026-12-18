package models

// Invite statuses as shown to clients (expired is derived at read time).
const (
	InviteStatusActive    = "active"
	InviteStatusUsed      = "used"
	InviteStatusExpired   = "expired"
	InviteStatusCancelled = "cancelled"
)

// CreateInviteRequest is the body of POST /api/invites.
type CreateInviteRequest struct {
	StudentName  string `json:"student_name"`
	Phone        string `json:"phone"`
	CategoryCode string `json:"category_code"`
}

// CreateInviteResult is the answer of a created invite; link is returned only here.
type CreateInviteResult struct {
	InviteID  int64  `json:"invite_id"`
	Link      string `json:"link"`
	ExpiresAt string `json:"expires_at"`
}

// InviteRow is one invite as the database functions return it (the phone decrypted; never sent to a client).
type InviteRow struct {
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

// Invite is one invite as a client sees it, with the phone masked. instructor_id and instructor_name are
// set on the staff list only.
type Invite struct {
	InviteID           int64   `json:"invite_id"`
	InstructorID       *int64  `json:"instructor_id,omitempty"`
	InstructorName     *string `json:"instructor_name,omitempty"`
	StudentName        string  `json:"student_name"`
	StudentPhoneMasked string  `json:"student_phone_masked"`
	CategoryCode       string  `json:"category_code"`
	CategoryLabel      string  `json:"category_label"`
	Status             string  `json:"status"`
	ExpiresAt          string  `json:"expires_at"`
	UsedAt             *string `json:"used_at"`
	PurchaseID         *int64  `json:"purchase_id"`
	DateCreated        string  `json:"date_created"`
}

// InviteList is the answer of the invite lists; count is the rows returned.
type InviteList struct {
	Invites []Invite `json:"invites"`
	Count   int      `json:"count"`
}

// InviteListRequest is the query of GET /api/invites/mine and GET /api/invites (instructor_id is read by the
// staff list only).
type InviteListRequest struct {
	Status       string `form:"status"`
	InstructorID int64  `form:"instructor_id"`
	Limit        int    `form:"limit"`
	Offset       int    `form:"offset"`
}

// VerifyInviteRequest is the body of POST /api/invites/verify.
type VerifyInviteRequest struct {
	Code string `json:"code"`
}

// VerifyInviteResult is the public answer of a valid code; it never carries the phone.
type VerifyInviteResult struct {
	StudentFirstName string `json:"student_first_name"`
	CategoryCode     string `json:"category_code"`
	CategoryLabel    string `json:"category_label"`
}

// CancelInviteResult is the answer of a cancelled invite.
type CancelInviteResult struct {
	InviteID int64  `json:"invite_id"`
	Status   string `json:"status"`
}

// InviteCreateRow is the p_result of spo_invite_create.
type InviteCreateRow struct {
	OK        bool   `json:"ok"`
	Reason    string `json:"reason"`
	InviteID  int64  `json:"invite_id"`
	ExpiresAt string `json:"expires_at"`
}

// InviteCancelRow is the p_result of spo_invite_cancel.
type InviteCancelRow struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}
