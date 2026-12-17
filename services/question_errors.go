package services

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// QuestionError is a client error (HTTP 4xx) from the question, test and attempt services. Code is the
// machine-readable reason the frontend switches on; Data carries what the screen needs (a usage list,
// the current row, the field errors).
type QuestionError struct {
	Status  int
	Code    string
	Message string
	Data    map[string]any
}

func (e *QuestionError) Error() string { return e.Message }

func questionError(status int, code, message string, data map[string]any) *QuestionError {
	if data == nil {
		data = map[string]any{}
	}
	data["code"] = code
	return &QuestionError{Status: status, Code: code, Message: message, Data: data}
}

// AsQuestionError returns the QuestionError inside err, if any.
func AsQuestionError(err error) (*QuestionError, bool) {
	var qe *QuestionError
	if errors.As(err, &qe) {
		return qe, true
	}
	return nil, false
}

// dbCodeMessages maps the code word a procedure raises (the exception message) to the client error.
// SQLSTATEs used by the procedures: P0404 not found, P0403 not allowed, P0409 conflict with state,
// P0412 stale write, P0422 refused input, 22023 invalid parameter.
var dbCodeMessages = map[string]struct {
	status  int
	message string
}{
	"not_found":                      {http.StatusNotFound, "Not found"},
	"question_not_found":             {http.StatusNotFound, "Question not found"},
	"test_not_found":                 {http.StatusNotFound, "Test not found"},
	"attempt_not_found":              {http.StatusNotFound, "Attempt not found"},
	"price_not_found":                {http.StatusNotFound, "Not found"},
	"not_owner":                      {http.StatusForbidden, "Only the author of this question can do that"},
	"stale_write":                    {http.StatusConflict, "This was saved by someone else after you opened it"},
	"question_in_use":                {http.StatusConflict, "This question is used by tests or has graded answers. Archive it instead."},
	"question_archived":              {http.StatusConflict, "Archived questions cannot be changed. Restore the question first."},
	"question_published":             {http.StatusConflict, "A published question cannot be edited. Unpublish it first."},
	"question_not_published":         {http.StatusConflict, "Only published questions can be added to a test."},
	"category_mismatch":              {http.StatusConflict, "The question is for a different licence category than the test."},
	"invalid_transition":             {http.StatusConflict, "That change is not possible from the current status."},
	"test_published":                 {http.StatusConflict, "A published test cannot be changed. Unpublish it first."},
	"test_empty":                     {http.StatusConflict, "Add at least one question before publishing the test."},
	"test_has_unpublished_questions": {http.StatusConflict, "Every question in the test must be published and not archived."},
	"test_has_answers":               {http.StatusConflict, "Students have already answered this question in the test, so it cannot be removed."},
	"attempt_finished":               {http.StatusConflict, "This attempt is already finished."},
	"time_expired":                   {http.StatusConflict, "The time for this attempt is over."},
	"duplicate_answer":               {http.StatusConflict, "This question is already answered in this attempt."},
	"cannot_finish_empty":            {http.StatusConflict, "Answer at least one question before submitting."},
	"question_not_in_test":           {http.StatusUnprocessableEntity, "That question is not part of this test."},
	"no_correct_option":              {http.StatusUnprocessableEntity, "Mark at least one option as correct before publishing."},
	"lesson_required":                {http.StatusBadRequest, "A lesson quiz needs a lesson."},
	"lesson_not_allowed":             {http.StatusBadRequest, "A practice test is not tied to a lesson."},
	"invalid_status":                 {http.StatusBadRequest, "Unknown status."},
}

// MapQuestionDBError turns the procedures' exceptions into QuestionErrors. Anything else comes back
// unchanged so the controller answers 500. The same mapping serves questions, tests and attempts.
func MapQuestionDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if m, ok := dbCodeMessages[pgErr.Message]; ok {
		return questionError(m.status, pgErr.Message, m.message, nil)
	}
	switch pgErr.Code {
	case "23514", "22P02", "22023":
		return questionError(http.StatusBadRequest, "invalid_input", "The data was rejected by the database", nil)
	case "23503":
		return questionError(http.StatusConflict, "conflict", "The record is still referenced by other data", nil)
	}
	return err
}
