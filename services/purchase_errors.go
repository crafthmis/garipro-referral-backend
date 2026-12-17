package services

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// The purchase answers are InstructorErrors, so the controllers answer them with the same helper as the
// other errors of the domain (respondInstructorError).

// purchaseDBStatus maps the code word the purchase procedures raise (the exception message) to a plain answer.
var purchaseDBStatus = map[string]struct {
	status  int
	message string
}{
	"category_invalid":  {http.StatusUnprocessableEntity, "Choose a licence category from the list"},
	"already_purchased": {http.StatusConflict, "You already bought this category"},
	"price_missing":     {http.StatusConflict, "This category has no price yet. Contact GariPro support."},
	"account_exists":    {http.StatusConflict, "An account with this email address or phone number already exists. Sign in instead."},
}

// MapPurchaseDBError turns the purchase procedures' exceptions (category_invalid, already_purchased,
// price_missing, account_exists) into InstructorErrors. Anything else comes back unchanged.
func MapPurchaseDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if m, ok := purchaseDBStatus[pgErr.Message]; ok {
			return instructorError(m.status, pgErr.Message, m.message, nil)
		}
	}
	return MapInstructorDBError(err)
}
