package services

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// InstructorError is a client error (HTTP 4xx) of the instructor domain (applications, instructors,
// staff users). Code is the machine-readable reason (also in Data["code"]); Data carries field errors.
type InstructorError struct {
	Status  int
	Code    string
	Message string
	Data    map[string]any
}

func (e *InstructorError) Error() string { return e.Message }

func instructorError(status int, code, message string, data map[string]any) *InstructorError {
	if data == nil {
		data = map[string]any{}
	}
	data["code"] = code
	return &InstructorError{Status: status, Code: code, Message: message, Data: data}
}

// AsInstructorError returns the InstructorError inside err, if any.
func AsInstructorError(err error) (*InstructorError, bool) {
	var ie *InstructorError
	if errors.As(err, &ie) {
		return ie, true
	}
	return nil, false
}

// InstructorFieldError names one bad field of an instructor form.
type InstructorFieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// instructorValidationError is the 422 validation_failed answer listing every bad field.
func instructorValidationError(fields []InstructorFieldError) *InstructorError {
	return instructorError(http.StatusUnprocessableEntity, "validation_failed", "The form needs a change",
		map[string]any{"fields": fields})
}

func singleFieldError(field, message string) *InstructorError {
	return instructorValidationError([]InstructorFieldError{{Field: field, Message: message}})
}

// instructorDBStatus maps the code word a procedure raises (the exception message) to a plain answer.
var instructorDBStatus = map[string]struct {
	status  int
	message string
}{
	"application_not_found":   {http.StatusNotFound, "Application not found"},
	"instructor_not_found":    {http.StatusNotFound, "Instructor not found"},
	"file_not_found":          {http.StatusNotFound, "File not found"},
	"application_not_pending": {http.StatusConflict, "This application was already decided"},
	"already_suspended":       {http.StatusConflict, "This instructor is already suspended"},
	"not_suspended":           {http.StatusConflict, "This instructor is not suspended"},
	"licence_taken":           {http.StatusConflict, "This licence number is already registered. Contact GariPro support."},
	"national_id_taken":       {http.StatusConflict, "This person was just approved by someone else; try again"},
	"file_exists":             {http.StatusConflict, "This application already has that file"},
	"no_change":               {http.StatusUnprocessableEntity, "Nothing was changed"},
	"invalid_status":          {http.StatusUnprocessableEntity, "Unknown status"},
	"invalid_role":            {http.StatusUnprocessableEntity, "That role cannot be created here"},
	"referral_required":       {http.StatusForbidden, "Open sign-up is closed. Use the link you were sent."},
	"already_instructor":      {http.StatusConflict, "This person is already an instructor"},
	"referral_limit":          {http.StatusTooManyRequests, "You have too many open referrals. Wait for some to be used or expire."},
	"referral_not_found":      {http.StatusNotFound, "Referral not found"},
	"referral_not_open":       {http.StatusConflict, "This referral is not open"},
	"invalid_county":          {http.StatusUnprocessableEntity, "Choose a county from the list"},
}

// instructorDBFields maps a validation code word to its form field and message (answered as 422
// validation_failed with data.fields).
var instructorDBFields = map[string]InstructorFieldError{
	"reason_required":       {"reason", "Give a reason"},
	"reason_too_long":       {"reason", "The reason is too long (500 characters at most)"},
	"source_required":       {"source", "Give the source of the decision"},
	"source_too_long":       {"source", "The source is too long (300 characters at most)"},
	"first_name_required":   {"first_name", "The first name is required"},
	"last_name_required":    {"last_name", "The last name is required"},
	"name_too_long":         {"name", "The name is too long"},
	"email_required":        {"email", "The email address is required"},
	"phone_required":        {"phone", "The phone number is required"},
	"national_id_required":  {"national_id_number", "The national ID number is required"},
	"licence_required":      {"licence_number", "The licence number is required"},
	"school_required":       {"school_id", "Choose a school or add a new one"},
	"invalid_school_choice": {"school_id", "Choose an existing school or add a new one, not both"},
	"branch_text_too_long":  {"branch_text", "The branch is too long (150 characters at most)"},
	"invalid_kind":          {"file", "Unknown kind of file"},
	"invalid_file":          {"file", "The file is not valid"},
	"photo_must_be_image":   {"photo", "This file must be a JPEG or PNG image"},
	"invalid_id_type":       {"id_type", "Choose a valid ID type"},
	"contact_required":      {"email", "Give an email address or a phone number"},
	"first_name_too_long":   {"first_name", "The first name is too long (100 characters at most)"},
}

// MapInstructorDBError turns the procedures' exceptions into InstructorErrors; school codes (school
// not found, merged, name and county checks) fall through to MapSchoolDBError, so the caller may get
// a *SchoolError. Anything else comes back unchanged so the controller answers 500.
func MapInstructorDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	code := pgErr.Message
	if f, ok := instructorDBFields[code]; ok {
		// The file errors name the kind (the form field) in DETAIL.
		if (code == "invalid_file" || code == "photo_must_be_image") && strings.TrimSpace(pgErr.Detail) != "" {
			f.Field = strings.TrimSpace(pgErr.Detail)
		}
		return instructorValidationError([]InstructorFieldError{f})
	}
	if m, ok := instructorDBStatus[code]; ok {
		return instructorError(m.status, code, m.message, nil)
	}
	switch code {
	case "contact_taken":
		field := strings.TrimSpace(pgErr.Detail)
		if field != "email" && field != "phone" {
			field = "email"
		}
		label := "email address"
		if field == "phone" {
			label = "phone number"
		}
		return instructorError(http.StatusConflict, "contact_taken",
			"This "+label+" already belongs to another account. Contact GariPro support.", map[string]any{"field": field})
	case "files_required":
		var fields []InstructorFieldError
		for _, k := range strings.Split(pgErr.Detail, ",") {
			if k = strings.TrimSpace(k); k != "" {
				fields = append(fields, InstructorFieldError{Field: k, Message: "Attach this file"})
			}
		}
		if len(fields) == 0 {
			fields = []InstructorFieldError{{Field: "files", Message: "Attach all four files"}}
		}
		return instructorValidationError(fields)
	}
	return MapSchoolDBError(err)
}

// UploadTooLargeError is the 413 file_too_large answer for a request body over the upload limit.
func UploadTooLargeError() *StorageError { return storageTooLarge() }
