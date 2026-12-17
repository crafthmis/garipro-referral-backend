package models

import "encoding/json"

// Attempt statuses.
const (
	AttemptInProgress = "in_progress"
	AttemptCompleted  = "completed"
)

// StartAttemptRequest is the body of POST /tests/:id/attempts. Retake starts a new run after a finished one.
type StartAttemptRequest struct {
	Retake bool `json:"retake"`
}

// StartAttemptResult says which attempt the student is on.
type StartAttemptResult struct {
	AttemptID uint   `json:"tta_id"`
	Status    string `json:"status"`
	AttemptNo int    `json:"attempt_no"`
	Resumed   bool   `json:"resumed"`
}

// SubmitAnswerRequest is the body of POST /attempts/:id/answers. SelectedOptionIndices are 0-based option positions.
type SubmitAnswerRequest struct {
	QuestionID            uint  `json:"qst_id" binding:"required"`
	SelectedOptionIndices []int `json:"selected_option_indices"`
	TimeSpentSeconds      *int  `json:"time_spent_seconds"`
}

// SubmitAnswerResult is the grade of one answer.
type SubmitAnswerResult struct {
	AnswerID  uint    `json:"sta_id"`
	IsCorrect bool    `json:"is_correct"`
	RawScore  float64 `json:"raw_score"`
}

// AttemptClock is the clock and progress of an attempt, computed in whole seconds by the database.
type AttemptClock struct {
	AttemptID        uint   `json:"tta_id"`
	TestID           uint   `json:"tst_id"`
	AttemptNo        int    `json:"attempt_no"`
	Status           string `json:"status"`
	Finished         bool   `json:"finished"`
	TimeLimitSeconds *int   `json:"time_limit_seconds"`
	ElapsedSeconds   int    `json:"elapsed_seconds"`
	RemainingSeconds *int   `json:"remaining_seconds"`
	Expired          bool   `json:"expired"`
	HardExpired      bool   `json:"hard_expired"`
	AnsweredQstIDs   []uint `json:"answered_qst_ids"`
	TotalQuestions   int    `json:"total_questions"`
	TotalScore       *int   `json:"total_score"`
	Passed           *bool  `json:"passed"`
	TimedOut         bool   `json:"timed_out"`
}

// FinishAttemptResult is the grade of a finished attempt.
type FinishAttemptResult struct {
	AttemptID         uint `json:"tta_id"`
	TotalScore        int  `json:"total_score"`
	TotalQuestions    int  `json:"total_questions"`
	QuestionsAnswered int  `json:"questions_answered"`
	Passed            bool `json:"passed"`
	TimedOut          bool `json:"timed_out"`
}

// AttemptReviewItem is one question of a finished attempt with the right answer revealed.
type AttemptReviewItem struct {
	QuestionID            uint            `json:"qst_id"`
	Name                  string          `json:"name"`
	QuestionType          string          `json:"question_type"`
	Data                  json.RawMessage `json:"data"`
	Answered              bool            `json:"answered"`
	SelectedOptionIndices []int           `json:"selected_option_indices"`
	IsCorrect             bool            `json:"is_correct"`
	RawScore              float64         `json:"raw_score"`
}

// AttemptResult is the summary of an attempt and, when finished, its review.
type AttemptResult struct {
	AttemptID         uint                `json:"tta_id"`
	TestID            uint                `json:"tst_id"`
	TestTitle         string              `json:"test_title"`
	TestType          string              `json:"test_type"`
	LicenceCategory   string              `json:"licence_category"`
	AttemptNo         int                 `json:"attempt_no"`
	Status            string              `json:"status"`
	PassMark          int                 `json:"pass_mark"`
	TotalScore        *int                `json:"total_score"`
	TotalQuestions    *int                `json:"total_questions"`
	QuestionsAnswered *int                `json:"questions_answered"`
	Passed            *bool               `json:"passed"`
	TimedOut          bool                `json:"timed_out"`
	StartedAt         string              `json:"started_at"`
	CompletedAt       *string             `json:"completed_at"`
	Review            []AttemptReviewItem `json:"review"`
}

// AttemptSummary is one row of the student's attempt list.
type AttemptSummary struct {
	AttemptID         uint    `json:"tta_id"`
	TestID            uint    `json:"tst_id"`
	TestTitle         string  `json:"test_title"`
	TestType          string  `json:"test_type"`
	LicenceCategory   string  `json:"licence_category"`
	AttemptNo         int     `json:"attempt_no"`
	Status            string  `json:"status"`
	TotalScore        *int    `json:"total_score"`
	TotalQuestions    *int    `json:"total_questions"`
	QuestionsAnswered *int    `json:"questions_answered"`
	Passed            *bool   `json:"passed"`
	TimedOut          bool    `json:"timed_out"`
	StartedAt         string  `json:"started_at"`
	CompletedAt       *string `json:"completed_at"`
}

// AttemptListResult is the reply of GET /attempts/my.
type AttemptListResult struct {
	Items  []AttemptSummary `json:"items"`
	Total  int              `json:"total"`
	Limit  int              `json:"limit"`
	Offset int              `json:"offset"`
}
