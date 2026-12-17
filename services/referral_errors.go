package services

import "net/http"

// The referral answers are InstructorErrors, so the instructor controllers answer them like the other
// errors of the domain. Codes raised by the procedures (referral_required, already_instructor,
// referral_limit, referral_not_found, referral_not_open, invalid_id_type, contact_required) are in
// instructorDBStatus and instructorDBFields (instructor_errors.go).

// referralRequired is the 403 answer of a sign-up without a valid apply token.
func referralRequired() *InstructorError {
	return instructorError(http.StatusForbidden, "referral_required",
		instructorDBStatus["referral_required"].message, nil)
}

// linkInvalid is the 404 answer for a link that is unknown, used, expired or revoked (never says which).
func linkInvalid() *InstructorError {
	return instructorError(http.StatusNotFound, "link_invalid", "This link is not valid any more. Ask for a new one.", nil)
}

// referralMismatch is the 422 answer for a wrong try (never says which part was wrong).
func referralMismatch(attemptsLeft int) *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, "referral_mismatch",
		"The details do not match this link", map[string]any{"attempts_left": attemptsLeft})
}

// referralLocked is the 423 answer for a link locked by wrong tries.
func referralLocked() *InstructorError {
	return instructorError(http.StatusLocked, "referral_locked",
		"This link is locked after too many wrong tries. Ask for a new one.", nil)
}

// MapReferralDBError turns the referral procedures' exceptions into InstructorErrors (it is
// MapInstructorDBError, which knows the referral codes). Anything else comes back unchanged.
func MapReferralDBError(err error) error { return MapInstructorDBError(err) }
