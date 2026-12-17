package models

import "encoding/json"

// Licence categories sold by the platform (spec R2). "A taxi" is stored as A_TAXI.
const (
	LicenceCategoryA     = "A"
	LicenceCategoryATaxi = "A_TAXI"
	LicenceCategoryB1    = "B1"
	LicenceCategoryB2    = "B2"
	LicenceCategoryC     = "C"
)

// Question and test publication states.
const (
	StatusDraft       = "draft"
	StatusPublished   = "published"
	StatusUnpublished = "unpublished"
)

// Roles that may author a question. Instructors are accepted by the schema for stage R8 but no route lets them write yet.
const (
	AuthorRoleContentCreator = "content_creator"
	AuthorRoleInstructor     = "instructor"
	AuthorRoleAdmin          = "admin"
)

// Question types.
const (
	QuestionTypeGeneral = "general"
	QuestionTypeSign    = "sign"
)

// Question is one question as the staff view returns it (correct answers included).
type Question struct {
	ID              uint            `json:"qst_id"`
	AuthorID        uint            `json:"author_id"`
	AuthorRole      string          `json:"author_role"`
	LicenceCategory string          `json:"licence_category"`
	QuestionType    string          `json:"question_type"`
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	Data            json.RawMessage `json:"data"`
	Metadata        json.RawMessage `json:"metadata"`
	Status          string          `json:"status"`
	PublishedAt     *string         `json:"published_at,omitempty"`
	IsArchived      bool            `json:"is_archived"`
	ArchivedAt      *string         `json:"archived_at,omitempty"`
	UpdatedBy       *uint           `json:"updated_by,omitempty"`
	DateCreated     string          `json:"date_created"`
	LastUpdated     string          `json:"last_updated"`
	// RowVersion is the microseconds of last_updated. Send it back as expected_row_version on a save and
	// the server refuses the write if someone saved in between.
	RowVersion string `json:"row_version"`
}

// QuestionListItem is one row of the staff question list.
type QuestionListItem struct {
	ID              uint            `json:"qst_id"`
	AuthorID        uint            `json:"author_id"`
	AuthorRole      string          `json:"author_role"`
	LicenceCategory string          `json:"licence_category"`
	QuestionType    string          `json:"question_type"`
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	Data            json.RawMessage `json:"data"`
	Metadata        json.RawMessage `json:"metadata"`
	Status          string          `json:"status"`
	IsArchived      bool            `json:"is_archived"`
	ArchivedAt      *string         `json:"archived_at,omitempty"`
	TestsCount      int             `json:"tests_count"`
	AnswersCount    int             `json:"answers_count"`
	DateCreated     string          `json:"date_created"`
	LastUpdated     string          `json:"last_updated"`
	RowVersion      string          `json:"row_version"`
}

// QuestionFacets counts the list by status over every filter except status.
type QuestionFacets struct {
	Status map[string]int `json:"status"`
}

// PaginatedQuestionsResult is the reply of the question list.
type PaginatedQuestionsResult struct {
	Items  []QuestionListItem `json:"items"`
	Total  int                `json:"total"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
	Facets QuestionFacets     `json:"facets"`
}

// CreateQuestionRequest is the body of POST /questions. The author comes from the token, never the body.
type CreateQuestionRequest struct {
	LicenceCategory string          `json:"licence_category" binding:"required"`
	QuestionType    string          `json:"question_type"`
	Name            string          `json:"name" binding:"required"`
	Description     string          `json:"description"`
	Data            json.RawMessage `json:"data"`
	Metadata        json.RawMessage `json:"metadata"`

	AuthorID   uint   `json:"-"`
	AuthorRole string `json:"-"`
}

// UpdateQuestionRequest is the body of PUT /questions/:id. A nil field is left unchanged.
type UpdateQuestionRequest struct {
	LicenceCategory    *string         `json:"licence_category"`
	QuestionType       *string         `json:"question_type"`
	Name               *string         `json:"name"`
	Description        *string         `json:"description"`
	Data               json.RawMessage `json:"data"`
	Metadata           json.RawMessage `json:"metadata"`
	ExpectedRowVersion *string         `json:"expected_row_version"`

	QuestionID uint `json:"-"`
	UserID     uint `json:"-"`
	IsStaff    bool `json:"-"`
}

// QuestionListRequest holds the query string of GET /questions.
type QuestionListRequest struct {
	Owner           string `form:"owner"` // "me" = only my questions
	LicenceCategory string `form:"licence_category"`
	QuestionType    string `form:"question_type"`
	Status          string `form:"status"`
	Archived        string `form:"archived"` // active (default) | archived | all
	Search          string `form:"search"`
	SortBy          string `form:"sort_by"`
	SortDir         string `form:"sort_dir"`
	Page            int    `form:"page"`
	PageSize        int    `form:"page_size"`
}

// SetDefaults fills the paging and sort defaults.
func (r *QuestionListRequest) SetDefaults() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 {
		r.PageSize = 20
	}
	if r.PageSize > 100 {
		r.PageSize = 100
	}
	if r.Archived == "" {
		r.Archived = "active"
	}
	if r.SortDir != "asc" {
		r.SortDir = "desc"
	}
}

// GetOffset is the SQL offset of the requested page.
func (r *QuestionListRequest) GetOffset() int { return (r.Page - 1) * r.PageSize }

// QuestionUsageTest is one active test that uses a question and how many graded answers it has for it.
type QuestionUsageTest struct {
	TestID   uint   `json:"tst_id"`
	Title    string `json:"title"`
	TestType string `json:"test_type"`
	Status   string `json:"status"`
	Answers  int    `json:"answers"`
}

// QuestionUsage says where a question is used. answers_count counts every graded answer for it.
type QuestionUsage struct {
	QuestionID   uint                `json:"qst_id"`
	TestsCount   int                 `json:"tests_count"`
	AnswersCount int                 `json:"answers_count"`
	Tests        []QuestionUsageTest `json:"tests"`
}
