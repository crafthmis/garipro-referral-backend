package models

import "encoding/json"

// Test types.
const (
	TestTypeLessonQuiz = "lesson_quiz"
	TestTypePractice   = "practice"
)

// Test is a test header (list rows carry no questions).
type Test struct {
	ID               uint       `json:"tst_id"`
	CreatedBy        uint       `json:"created_by,omitempty"`
	LicenceCategory  string     `json:"licence_category"`
	TestType         string     `json:"test_type"`
	LessonID         *uint      `json:"lesson_id"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	TimeLimitMinutes *int       `json:"time_limit_minutes"`
	PassMark         int        `json:"pass_mark"`
	Status           string     `json:"status"`
	QuestionCount    int        `json:"question_count"`
	DateCreated      string     `json:"date_created"`
	LastUpdated      string     `json:"last_updated"`
	RowVersion       string     `json:"row_version"`
	Questions        []TestItem `json:"questions,omitempty"`
}

// TestItem is one question inside a test. For students data has no isCorrect and no explanation.
type TestItem struct {
	QuestionID   uint            `json:"qst_id"`
	SortOrder    int             `json:"sort_order"`
	QuestionType string          `json:"question_type"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Status       string          `json:"status"`
	Metadata     json.RawMessage `json:"metadata"`
	Data         json.RawMessage `json:"data"`
}

// TestListResult is the reply of GET /tests.
type TestListResult struct {
	Items  []Test `json:"items"`
	Total  int    `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

// TestListRequest holds the query string of GET /tests.
type TestListRequest struct {
	LicenceCategory string `form:"licence_category"`
	TestType        string `form:"test_type"`
	LessonID        uint   `form:"lesson_id"`
	Status          string `form:"status"`
	Page            int    `form:"page"`
	PageSize        int    `form:"page_size"`
}

// SetDefaults fills the paging defaults.
func (r *TestListRequest) SetDefaults() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 {
		r.PageSize = 20
	}
	if r.PageSize > 100 {
		r.PageSize = 100
	}
}

// GetOffset is the SQL offset of the requested page.
func (r *TestListRequest) GetOffset() int { return (r.Page - 1) * r.PageSize }

// CreateTestRequest is the body of POST /tests.
type CreateTestRequest struct {
	LicenceCategory  string `json:"licence_category" binding:"required"`
	TestType         string `json:"test_type" binding:"required"`
	LessonID         *uint  `json:"lesson_id"`
	Title            string `json:"title" binding:"required"`
	Description      string `json:"description"`
	TimeLimitMinutes *int   `json:"time_limit_minutes"`
	PassMark         *int   `json:"pass_mark"`

	CreatedBy uint `json:"-"`
}

// UpdateTestRequest is the body of PUT /tests/:id. A nil field is unchanged; clear_time_limit removes the limit.
type UpdateTestRequest struct {
	Title              *string `json:"title"`
	Description        *string `json:"description"`
	TimeLimitMinutes   *int    `json:"time_limit_minutes"`
	ClearTimeLimit     bool    `json:"clear_time_limit"`
	PassMark           *int    `json:"pass_mark"`
	ExpectedRowVersion *string `json:"expected_row_version"`

	TestID uint `json:"-"`
}

// AddTestQuestionRequest is the body of POST /tests/:id/questions.
type AddTestQuestionRequest struct {
	QuestionID uint `json:"qst_id" binding:"required"`
	SortOrder  *int `json:"sort_order"`
}
