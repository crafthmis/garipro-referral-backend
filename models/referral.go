package models

// Referral statuses (docs/instructor_api.md). "expired" is an open referral past its expiry.
const (
	ReferralStatusOpen    = "open"
	ReferralStatusUsed    = "used"
	ReferralStatusExpired = "expired"
	ReferralStatusRevoked = "revoked"
	ReferralStatusLocked  = "locked"
)

// CreateReferralRequest is the body of POST /referrals: an ID type code, the ID number and at least
// one of email or phone.
type CreateReferralRequest struct {
	IDType    string  `json:"id_type"`
	IDNumber  string  `json:"id_number"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	FirstName *string `json:"first_name"`
}

// Referral is a referral as the referrer and staff see it: contacts masked, no ID number, no link.
type Referral struct {
	ReferralID    uint    `json:"referral_id"`
	Status        string  `json:"status"`
	IDType        string  `json:"id_type"`
	IDTypeName    string  `json:"id_type_name"`
	EmailMasked   *string `json:"email_masked"`
	PhoneMasked   *string `json:"phone_masked"`
	FirstName     *string `json:"first_name"`
	ReferrerUsrID uint    `json:"referrer_usr_id"`
	ReferrerName  *string `json:"referrer_name"`
	ExpiresAt     string  `json:"expires_at"`
	UsedAt        *string `json:"used_at"`
	ApplicationID *uint   `json:"application_id"`
	DateCreated   string  `json:"date_created"`
}

// ReferralRow is a referral as the database returns it: the contacts are decrypted but not masked yet.
// It never leaves the services.
type ReferralRow struct {
	ReferralID    uint    `json:"referral_id"`
	Status        string  `json:"status"`
	IDType        string  `json:"id_type"`
	IDTypeName    string  `json:"id_type_name"`
	Email         *string `json:"email"`
	Phone         *string `json:"phone"`
	FirstName     *string `json:"first_name"`
	ReferrerUsrID uint    `json:"referrer_usr_id"`
	ReferrerName  *string `json:"referrer_name"`
	ExpiresAt     string  `json:"expires_at"`
	UsedAt        *string `json:"used_at"`
	ApplicationID *uint   `json:"application_id"`
	DateCreated   string  `json:"date_created"`
}

// ReferralRowList is the database list answer before masking.
type ReferralRowList struct {
	Items  []ReferralRow `json:"items"`
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}

// ReferralList is the list of referrals (the instructor's own or all).
type ReferralList struct {
	Items  []Referral `json:"items"`
	Total  int        `json:"total"`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
}

// ReferralListRequest is the query of the referral lists.
type ReferralListRequest struct {
	Status string `form:"status"`
	Q      string `form:"q"`
	Limit  int    `form:"limit"`
	Offset int    `form:"offset"`
}

// ReferralNotified says which of the two channels carried the link.
type ReferralNotified struct {
	Email bool `json:"email"`
	SMS   bool `json:"sms"`
}

// CreateReferralResult answers POST /referrals (201). The link itself is never part of it.
type CreateReferralResult struct {
	ReferralID uint             `json:"referral_id"`
	Status     string           `json:"status"`
	ExpiresAt  string           `json:"expires_at"`
	Replaced   bool             `json:"replaced"`
	Notified   ReferralNotified `json:"notified"`
}

// VerifyReferralRequest is the body of POST /referrals/verify.
type VerifyReferralRequest struct {
	Token    string `json:"token"`
	Contact  string `json:"contact"`
	IDType   string `json:"id_type"`
	IDNumber string `json:"id_number"`
}

// ReferralPrefill is what the sign-up form is pre-filled with after a successful verification.
type ReferralPrefill struct {
	FirstName *string `json:"first_name"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	IDType    string  `json:"id_type"`
	IDNumber  string  `json:"id_number"`
}

// VerifyReferralResult answers POST /referrals/verify (200).
type VerifyReferralResult struct {
	ApplyToken       string          `json:"apply_token"`
	ExpiresInSeconds int             `json:"expires_in_seconds"`
	Prefill          ReferralPrefill `json:"prefill"`
}

// ReferralVerifyRow is the database answer of fnc_referral_verify.
type ReferralVerifyRow struct {
	Result           string  `json:"result"`
	AttemptsLeft     int     `json:"attempts_left"`
	ReferralID       uint    `json:"referral_id"`
	FirstName        *string `json:"first_name"`
	Email            *string `json:"email"`
	Phone            *string `json:"phone"`
	IDType           string  `json:"id_type"`
	NationalIDNumber string  `json:"national_id_number"`
}
