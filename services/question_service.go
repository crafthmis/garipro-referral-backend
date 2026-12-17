package services

import (
	"context"
	"fmt"
	"net/http"

	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// CreateQuestion validates the payload, inserts a draft question and returns it with its real id,
// stored timestamps and row_version.
func CreateQuestion(ctx context.Context, req models.CreateQuestionRequest) (*models.Question, error) {
	req.LicenceCategory = NormalizeLicenceCategory(req.LicenceCategory)
	if req.QuestionType == "" {
		req.QuestionType = models.QuestionTypeGeneral
	}
	metadata, err := ValidateQuestion(req.LicenceCategory, req.QuestionType, req.Name, req.Data, req.Metadata, false)
	if err != nil {
		return nil, err
	}

	var (
		questionID  int
		dateCreated string
		lastUpdated string
		rowVersion  string
	)
	params := []db.OrderedParam{
		{Name: "p_author_id", Value: req.AuthorID},
		{Name: "p_author_role", Value: req.AuthorRole},
		{Name: "p_licence_category", Value: req.LicenceCategory},
		{Name: "p_question_type", Value: req.QuestionType},
		{Name: "p_name", Value: req.Name},
		{Name: "p_description", Value: req.Description},
		{Name: "p_data", Value: req.Data},
		{Name: "p_metadata", Value: metadata},
	}
	out := map[string]interface{}{
		"p_question_id":  &questionID,
		"p_date_created": &dateCreated,
		"p_last_updated": &lastUpdated,
		"p_row_version":  &rowVersion,
	}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_create_question", params, out); err != nil {
		return nil, fmt.Errorf("failed to create question: %w", MapQuestionDBError(err))
	}
	if questionID <= 0 {
		return nil, fmt.Errorf("failed to create question: the database did not return an id")
	}
	uid := req.AuthorID
	return &models.Question{
		ID:              uint(questionID),
		AuthorID:        req.AuthorID,
		AuthorRole:      req.AuthorRole,
		LicenceCategory: req.LicenceCategory,
		QuestionType:    req.QuestionType,
		Name:            req.Name,
		Description:     req.Description,
		Data:            req.Data,
		Metadata:        metadata,
		Status:          models.StatusDraft,
		UpdatedBy:       &uid,
		DateCreated:     dateCreated,
		LastUpdated:     lastUpdated,
		RowVersion:      rowVersion,
	}, nil
}

// UpdateQuestion validates what was sent, saves it and returns the question as stored. A stale
// expected_row_version comes back as a 409 stale_write carrying the current row.
func UpdateQuestion(ctx context.Context, req models.UpdateQuestionRequest) (*models.Question, error) {
	var licence, qtype, name string
	if req.LicenceCategory != nil {
		normalized := NormalizeLicenceCategory(*req.LicenceCategory)
		req.LicenceCategory = &normalized
		licence = normalized
	}
	if req.QuestionType != nil {
		qtype = *req.QuestionType
	}
	if req.Name != nil {
		name = *req.Name
		if name == "" {
			// An explicit empty name is a validation error, not "unchanged".
			name = " "
		}
	}

	// The data rules depend on the question type; when the request leaves it out, it is the stored one.
	if qtype == "" {
		current, err := GetQuestionByID(ctx, req.QuestionID)
		if err != nil {
			return nil, err
		}
		if current == nil {
			return nil, questionError(http.StatusNotFound, "not_found", "Question not found", nil)
		}
		qtype = current.QuestionType
	}
	if _, err := ValidateQuestion(licence, qtype, name, req.Data, req.Metadata, true); err != nil {
		return nil, err
	}

	var lastUpdated, rowVersion string
	params := []db.OrderedParam{
		{Name: "p_question_id", Value: req.QuestionID},
		{Name: "p_user_id", Value: req.UserID},
		{Name: "p_is_staff", Value: req.IsStaff},
		{Name: "p_licence_category", Value: req.LicenceCategory},
		{Name: "p_question_type", Value: req.QuestionType},
		{Name: "p_name", Value: req.Name},
		{Name: "p_description", Value: req.Description},
		{Name: "p_data", Value: nullJSON(req.Data)},
		{Name: "p_metadata", Value: nullJSON(req.Metadata)},
		{Name: "p_expected_row_version", Value: req.ExpectedRowVersion},
	}
	out := map[string]interface{}{"p_last_updated": &lastUpdated, "p_row_version": &rowVersion}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_update_question", params, out); err != nil {
		mapped := MapQuestionDBError(err)
		if qe, ok := mapped.(*QuestionError); ok && qe.Code == "stale_write" {
			if current, getErr := GetQuestionByID(ctx, req.QuestionID); getErr == nil && current != nil {
				qe.Data["current"] = current
			}
		}
		return nil, fmt.Errorf("failed to update question: %w", mapped)
	}
	return GetQuestionByID(ctx, req.QuestionID)
}

// nullJSON passes an absent JSON field as SQL NULL (keep the stored value).
func nullJSON(raw []byte) interface{} {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return string(raw)
}

// DeleteQuestion deletes an unused question. A used one is refused with 409 question_in_use and the usage
// the dialog needs; someone who is neither the author nor an admin gets 403.
func DeleteQuestion(ctx context.Context, questionID, userID uint, isAdmin bool) error {
	params := []db.OrderedParam{
		{Name: "p_question_id", Value: questionID},
		{Name: "p_user_id", Value: userID},
		{Name: "p_is_admin", Value: isAdmin},
	}
	if err := db.CallProcedure(ctx, "spo_delete_question", params); err != nil {
		mapped := MapQuestionDBError(err)
		if qe, ok := mapped.(*QuestionError); ok && qe.Code == "question_in_use" {
			if usage, usageErr := GetQuestionUsage(ctx, questionID); usageErr == nil {
				qe.Data["usage"] = usage
			}
		}
		return fmt.Errorf("failed to delete question: %w", mapped)
	}
	return nil
}

// GetQuestionUsage says which tests use a question and how many graded answers it has.
func GetQuestionUsage(ctx context.Context, questionID uint) (*models.QuestionUsage, error) {
	params := []db.OrderedParam{{Name: "p_question_id", Value: questionID}}
	var usage models.QuestionUsage
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_question_usage", params, &usage, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to get question usage: %w", err)
	}
	if usage.Tests == nil {
		usage.Tests = []models.QuestionUsageTest{}
	}
	return &usage, nil
}

// ArchiveQuestion archives (archive true) or restores a question and returns it. Archiving also
// unpublishes it; restoring leaves it unpublished.
func ArchiveQuestion(ctx context.Context, questionID, userID uint, isStaff, archive bool) (*models.Question, error) {
	params := []db.OrderedParam{
		{Name: "p_question_id", Value: questionID},
		{Name: "p_user_id", Value: userID},
		{Name: "p_is_staff", Value: isStaff},
		{Name: "p_archive", Value: archive},
	}
	if err := db.CallProcedure(ctx, "spo_archive_question", params); err != nil {
		return nil, fmt.Errorf("failed to archive question: %w", MapQuestionDBError(err))
	}
	return GetQuestionByID(ctx, questionID)
}

// SetQuestionStatus publishes (publish true) or unpublishes a question and returns it. Who may do it is
// decided by the route (content creator and admin).
func SetQuestionStatus(ctx context.Context, questionID, userID uint, publish bool) (*models.Question, error) {
	status := models.StatusUnpublished
	if publish {
		status = models.StatusPublished
	}
	params := []db.OrderedParam{
		{Name: "p_question_id", Value: questionID},
		{Name: "p_user_id", Value: userID},
		{Name: "p_status", Value: status},
	}
	if err := db.CallProcedure(ctx, "spo_set_question_status", params); err != nil {
		return nil, fmt.Errorf("failed to change question status: %w", MapQuestionDBError(err))
	}
	return GetQuestionByID(ctx, questionID)
}

// GetQuestionByID returns the staff view of a question (nil when it does not exist).
func GetQuestionByID(ctx context.Context, questionID uint) (*models.Question, error) {
	params := []db.OrderedParam{{Name: "p_question_id", Value: questionID}}
	var questions []models.Question
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_question_by_id", params, &questions, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to get question by ID: %w", err)
	}
	if len(questions) == 0 {
		return nil, nil
	}
	return &questions[0], nil
}

// GetQuestionsPaginated is the staff question list. owner=me limits it to the caller's own questions.
// search follows NormalizeQuestionSearch (under 2 characters = no search, over 100 = 400).
func GetQuestionsPaginated(ctx context.Context, userID uint, req models.QuestionListRequest) (*models.PaginatedQuestionsResult, error) {
	req.SetDefaults()
	search, tooLong := NormalizeQuestionSearch(req.Search)
	if tooLong {
		var errs questionFieldErrors
		errs.add("search", "Search text is too long (100 characters at most)")
		return nil, errs.asError("The search needs a change")
	}
	var errs questionFieldErrors
	licence := NormalizeLicenceCategory(req.LicenceCategory)
	if licence != "" && !IsValidLicenceCategory(licence) {
		errs.add("licence_category", "Unknown licence category")
	}
	if req.QuestionType != "" && !validQuestionTypes[req.QuestionType] {
		errs.add("question_type", "Unknown question type")
	}
	if req.Status != "" && !IsValidListStatus(req.Status) {
		errs.add("status", "Status must be draft, published or unpublished")
	}
	if req.Archived != "active" && req.Archived != "archived" && req.Archived != "all" {
		errs.add("archived", "archived must be active, archived or all")
	}
	if err := errs.asError("The filters need a change"); err != nil {
		return nil, err
	}

	var author interface{}
	if req.Owner == "me" {
		author = userID
	}
	params := []db.OrderedParam{
		{Name: "p_author_id", Value: author},
		{Name: "p_licence_category", Value: optionalText(licence)},
		{Name: "p_question_type", Value: optionalText(req.QuestionType)},
		{Name: "p_status", Value: optionalText(req.Status)},
		{Name: "p_search", Value: optionalText(search)},
		{Name: "p_archived", Value: req.Archived},
		{Name: "p_sort_by", Value: req.SortBy},
		{Name: "p_sort_dir", Value: req.SortDir},
		{Name: "p_limit", Value: req.PageSize},
		{Name: "p_offset", Value: req.GetOffset()},
	}
	var result models.PaginatedQuestionsResult
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_questions_paginated", params, &result, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to get paginated questions: %w", err)
	}
	if result.Items == nil {
		result.Items = []models.QuestionListItem{}
	}
	if result.Facets.Status == nil {
		result.Facets.Status = map[string]int{}
	}
	return &result, nil
}

// optionalText passes an empty string as SQL NULL.
func optionalText(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
