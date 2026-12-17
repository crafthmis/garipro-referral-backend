package services

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// SchoolError is a client error (HTTP 4xx) from the school registry. Code is the machine-readable
// reason (also in Data["code"]); Data carries field errors.
type SchoolError struct {
	Status  int
	Code    string
	Message string
	Data    map[string]any
}

func (e *SchoolError) Error() string { return e.Message }

func schoolError(status int, code, message string, data map[string]any) *SchoolError {
	if data == nil {
		data = map[string]any{}
	}
	data["code"] = code
	return &SchoolError{Status: status, Code: code, Message: message, Data: data}
}

// AsSchoolError returns the SchoolError inside err, if any.
func AsSchoolError(err error) (*SchoolError, bool) {
	var se *SchoolError
	if errors.As(err, &se) {
		return se, true
	}
	return nil, false
}

// schoolDBCodes maps the code word a procedure raises (the exception message). SQLSTATEs used:
// P0404 not found, P0409 conflict with state, P0422 refused input.
var schoolDBCodes = map[string]struct {
	status  int
	message string
}{
	"school_not_found":        {http.StatusNotFound, "School not found"},
	"branch_not_found":        {http.StatusNotFound, "Branch not found"},
	"school_merged":           {http.StatusConflict, "This school was merged into another one"},
	"target_merged":           {http.StatusConflict, "The school to merge into was itself merged"},
	"branch_merged":           {http.StatusConflict, "This branch was merged into another one"},
	"same_school":             {http.StatusUnprocessableEntity, "A school cannot be merged into itself"},
	"name_required":           {http.StatusUnprocessableEntity, "The name is required"},
	"name_too_long":           {http.StatusUnprocessableEntity, "The name is too long (150 characters at most)"},
	"invalid_name":            {http.StatusUnprocessableEntity, "The name must contain letters or digits"},
	"county_required":         {http.StatusUnprocessableEntity, "The county is required"},
	"invalid_county":          {http.StatusUnprocessableEntity, "Choose a county from the list"},
	"town_too_long":           {http.StatusUnprocessableEntity, "The town is too long (100 characters at most)"},
	"licence_number_too_long": {http.StatusUnprocessableEntity, "The licence number is too long (50 characters at most)"},
	"invalid_status":          {http.StatusUnprocessableEntity, "Unknown status"},
}

// MapSchoolDBError turns the procedures' exceptions into SchoolErrors. Anything else comes back
// unchanged so the controller answers 500.
func MapSchoolDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	// Edit refusals: the clashing school's id travels in DETAIL (data.school_id).
	switch pgErr.Message {
	case "school_exists":
		data := map[string]any{}
		if id, err := strconv.ParseUint(strings.TrimSpace(pgErr.Detail), 10, 32); err == nil {
			data["school_id"] = uint(id)
		}
		return schoolError(http.StatusConflict, "school_exists", "Another school already has that name in this county", data)
	case "reason_required", "reason_too_long":
		msg := "Give a reason"
		if pgErr.Message == "reason_too_long" {
			msg = "The reason is too long (500 characters at most)"
		}
		return schoolError(http.StatusUnprocessableEntity, "validation_failed", "The form needs a change",
			map[string]any{"fields": []SchoolFieldError{{"reason", msg}}})
	case "no_change":
		return schoolError(http.StatusUnprocessableEntity, "no_change", "Nothing was changed", nil)
	}
	if m, ok := schoolDBCodes[pgErr.Message]; ok {
		return schoolError(m.status, pgErr.Message, m.message, nil)
	}
	switch pgErr.Code {
	case "P0404":
		return schoolError(http.StatusNotFound, "not_found", "Not found", nil)
	case "P0409", "23505", "23503":
		return schoolError(http.StatusConflict, "conflict", "That conflicts with the current state", nil)
	case "P0422", "22023", "23514", "22P02":
		return schoolError(http.StatusUnprocessableEntity, "invalid_input", "The data was rejected by the database", nil)
	}
	return err
}
