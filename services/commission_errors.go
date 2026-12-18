package services

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// The commission and payout answers are InstructorErrors, so the controllers answer them with one helper
// (RespondCommissionError, which calls respondInstructorError) like the purchase errors.

func commissionNotFound(code, message string) *InstructorError {
	return instructorError(http.StatusNotFound, code, message, nil)
}

func payoutDetailsNotFound() *InstructorError {
	return commissionNotFound("payout_details_not_found", "This person has no payout details yet")
}

func kraPinRequired() *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, "kra_pin_required", "The KRA PIN is missing", nil)
}

func mpesaPhoneRequired() *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, "mpesa_phone_required", "The M-Pesa number is missing", nil)
}

func batchNotFound() *InstructorError {
	return commissionNotFound("batch_not_found", "Payout batch not found")
}

func payoutNotFound() *InstructorError {
	return commissionNotFound("payout_not_found", "Payout not found")
}

func payoutNotPending() *InstructorError {
	return instructorError(http.StatusConflict, "payout_not_pending", "This payout is not pending", nil)
}

func referenceTaken() *InstructorError {
	return instructorError(http.StatusConflict, "reference_taken", "This M-Pesa reference was already used", nil)
}

func purchaseNotFound() *InstructorError {
	return commissionNotFound("purchase_not_found", "Purchase not found")
}

func purchaseNotPaid() *InstructorError {
	return instructorError(http.StatusConflict, "purchase_not_paid", "Only a paid purchase can be refunded", nil)
}

// MapCommissionDBError turns the exceptions of the commission procedures into InstructorErrors: P0409 (the
// trigger that refuses deleting a commission or payout row and changing a paid one) answers 409
// record_locked. Anything else is left to MapInstructorDBError.
func MapCommissionDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "P0409" {
		return instructorError(http.StatusConflict, "record_locked", "This record can no longer be changed", nil)
	}
	return MapInstructorDBError(err)
}

func payoutScheduleInvalid(code, message string) *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, code, message, nil)
}
