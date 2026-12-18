package services

import "net/http"

// The invite answers are InstructorErrors, so the controllers answer them with one helper
// (RespondInviteError, which calls respondInstructorError) like the commission errors.

func inviteNotEligible() *InstructorError {
	return instructorError(http.StatusForbidden, "not_eligible",
		"Only an active instructor of a verified school can invite students", nil)
}

func inviteCategoryInvalid() *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, "category_invalid", "Choose a licence category from the list", nil)
}

func inviteSelfInvite() *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, "self_invite", "You cannot invite your own phone number", nil)
}

func inviteAlreadyOwned() *InstructorError {
	return instructorError(http.StatusConflict, "already_owned", "This student already bought or started this category", nil)
}

func inviteExists() *InstructorError {
	return instructorError(http.StatusConflict, "invite_exists", "This student already has an open invite for this category", nil)
}

func inviteDailyLimit() *InstructorError {
	return instructorError(http.StatusTooManyRequests, "daily_limit", "You reached the daily limit of invites. Try again tomorrow.", nil)
}

func inviteNotFound() *InstructorError {
	return instructorError(http.StatusNotFound, "invite_not_found", "Invite not found", nil)
}

func inviteNotActive() *InstructorError {
	return instructorError(http.StatusConflict, "invite_not_active", "This invite is not active", nil)
}

// inviteInvalid is the 404 answer for a code that is unknown, used, cancelled, expired or malformed (never
// says which).
func inviteInvalid() *InstructorError {
	return instructorError(http.StatusNotFound, "invite_invalid", "This invite is not valid any more. Ask for a new one.", nil)
}
