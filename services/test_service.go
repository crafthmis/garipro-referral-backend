package services

import (
	"context"
	"fmt"
	"net/http"

	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// CreateTest validates the header and inserts a draft test.
func CreateTest(ctx context.Context, req models.CreateTestRequest) (*models.Test, error) {
	req.LicenceCategory = NormalizeLicenceCategory(req.LicenceCategory)
	if err := ValidateTest(req.LicenceCategory, req.TestType, req.Title, req.LessonID, req.TimeLimitMinutes, req.PassMark, false); err != nil {
		return nil, err
	}
	var (
		testID     int
		rowVersion string
	)
	params := []db.OrderedParam{
		{Name: "p_created_by", Value: req.CreatedBy},
		{Name: "p_licence_category", Value: req.LicenceCategory},
		{Name: "p_test_type", Value: req.TestType},
		{Name: "p_lesson_id", Value: req.LessonID},
		{Name: "p_title", Value: req.Title},
		{Name: "p_description", Value: req.Description},
		{Name: "p_time_limit_minutes", Value: req.TimeLimitMinutes},
		{Name: "p_pass_mark", Value: req.PassMark},
	}
	out := map[string]interface{}{"p_test_id": &testID, "p_row_version": &rowVersion}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_create_test", params, out); err != nil {
		return nil, fmt.Errorf("failed to create test: %w", MapQuestionDBError(err))
	}
	if testID <= 0 {
		return nil, fmt.Errorf("failed to create test: the database did not return an id")
	}
	return GetTest(ctx, uint(testID), true)
}

// UpdateTest changes a draft or unpublished test and returns it.
func UpdateTest(ctx context.Context, req models.UpdateTestRequest) (*models.Test, error) {
	title := ""
	if req.Title != nil {
		title = *req.Title
		if title == "" {
			title = " "
		}
	}
	if err := ValidateTest("", "", title, nil, req.TimeLimitMinutes, req.PassMark, true); err != nil {
		return nil, err
	}
	var rowVersion string
	params := []db.OrderedParam{
		{Name: "p_test_id", Value: req.TestID},
		{Name: "p_title", Value: req.Title},
		{Name: "p_description", Value: req.Description},
		{Name: "p_time_limit_minutes", Value: req.TimeLimitMinutes},
		{Name: "p_clear_time_limit", Value: req.ClearTimeLimit},
		{Name: "p_pass_mark", Value: req.PassMark},
		{Name: "p_expected_row_version", Value: req.ExpectedRowVersion},
	}
	out := map[string]interface{}{"p_row_version": &rowVersion}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_update_test", params, out); err != nil {
		return nil, fmt.Errorf("failed to update test: %w", MapQuestionDBError(err))
	}
	return GetTest(ctx, req.TestID, true)
}

// SetTestStatus publishes or unpublishes a test and returns it.
func SetTestStatus(ctx context.Context, testID uint, publish bool) (*models.Test, error) {
	status := models.StatusUnpublished
	if publish {
		status = models.StatusPublished
	}
	params := []db.OrderedParam{{Name: "p_test_id", Value: testID}, {Name: "p_status", Value: status}}
	if err := db.CallProcedure(ctx, "spo_set_test_status", params); err != nil {
		return nil, fmt.Errorf("failed to change test status: %w", MapQuestionDBError(err))
	}
	return GetTest(ctx, testID, true)
}

// AddQuestionToTest adds a published question of the test's licence category and returns the test.
func AddQuestionToTest(ctx context.Context, testID uint, req models.AddTestQuestionRequest) (*models.Test, error) {
	params := []db.OrderedParam{
		{Name: "p_test_id", Value: testID},
		{Name: "p_question_id", Value: req.QuestionID},
		{Name: "p_sort_order", Value: req.SortOrder},
	}
	if err := db.CallProcedure(ctx, "spo_add_question_to_test", params); err != nil {
		return nil, fmt.Errorf("failed to add question to test: %w", MapQuestionDBError(err))
	}
	return GetTest(ctx, testID, true)
}

// RemoveQuestionFromTest removes a question from a test that is not published and has no answers for it.
func RemoveQuestionFromTest(ctx context.Context, testID, questionID uint) (*models.Test, error) {
	params := []db.OrderedParam{{Name: "p_test_id", Value: testID}, {Name: "p_question_id", Value: questionID}}
	if err := db.CallProcedure(ctx, "spo_remove_question_from_test", params); err != nil {
		return nil, fmt.Errorf("failed to remove question from test: %w", MapQuestionDBError(err))
	}
	return GetTest(ctx, testID, true)
}

// GetTest returns a test with its questions. staff true: any status, correct answers included.
// staff false: published tests only and no isCorrect / explanation in the questions.
// A missing (or, for students, unpublished) test is a 404.
func GetTest(ctx context.Context, testID uint, staff bool) (*models.Test, error) {
	params := []db.OrderedParam{{Name: "p_test_id", Value: testID}, {Name: "p_staff", Value: staff}}
	var tests []models.Test
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_test_by_id", params, &tests, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to get test: %w", err)
	}
	if len(tests) == 0 {
		return nil, questionError(http.StatusNotFound, "test_not_found", "Test not found", nil)
	}
	return &tests[0], nil
}

// GetTests lists tests. publishedOnly is the student view.
func GetTests(ctx context.Context, req models.TestListRequest, publishedOnly bool) (*models.TestListResult, error) {
	req.SetDefaults()
	licence := NormalizeLicenceCategory(req.LicenceCategory)
	var errs questionFieldErrors
	if licence != "" && !IsValidLicenceCategory(licence) {
		errs.add("licence_category", "Unknown licence category")
	}
	if req.TestType != "" && !validTestTypes[req.TestType] {
		errs.add("test_type", "Test type must be lesson_quiz or practice")
	}
	if req.Status != "" && !IsValidListStatus(req.Status) {
		errs.add("status", "Status must be draft, published or unpublished")
	}
	if err := errs.asError("The filters need a change"); err != nil {
		return nil, err
	}
	var lesson interface{}
	if req.LessonID > 0 {
		lesson = req.LessonID
	}
	params := []db.OrderedParam{
		{Name: "p_licence_category", Value: optionalText(licence)},
		{Name: "p_test_type", Value: optionalText(req.TestType)},
		{Name: "p_lesson_id", Value: lesson},
		{Name: "p_status", Value: optionalText(req.Status)},
		{Name: "p_published_only", Value: publishedOnly},
		{Name: "p_limit", Value: req.PageSize},
		{Name: "p_offset", Value: req.GetOffset()},
	}
	var result models.TestListResult
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_tests", params, &result, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to list tests: %w", err)
	}
	if result.Items == nil {
		result.Items = []models.Test{}
	}
	return &result, nil
}
