package services

import (
	"context"
	"fmt"
	"net/http"

	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// StartAttempt starts a run of a published test for a student, or hands back the open one (Resumed true).
// A finished latest attempt is returned unchanged unless retake is true. An unknown or unpublished test is 404.
func StartAttempt(ctx context.Context, userID, testID uint, retake bool) (*models.StartAttemptResult, error) {
	var (
		attemptID int
		status    string
		attemptNo int
	)
	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: userID},
		{Name: "p_tst_id", Value: testID},
		{Name: "p_retake", Value: retake},
	}
	out := map[string]interface{}{"p_attempt_id": &attemptID, "p_attempt_status": &status, "p_attempt_no": &attemptNo}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_start_attempt", params, out); err != nil {
		return nil, fmt.Errorf("failed to start attempt: %w", MapQuestionDBError(err))
	}
	if attemptID <= 0 {
		return nil, fmt.Errorf("failed to start attempt: the database did not return an id")
	}
	clock, err := GetAttemptClock(ctx, userID, uint(attemptID))
	resumed := err == nil && (len(clock.AnsweredQstIDs) > 0 || clock.ElapsedSeconds > 2)
	return &models.StartAttemptResult{AttemptID: uint(attemptID), Status: status, AttemptNo: attemptNo, Resumed: resumed && status == models.AttemptInProgress}, nil
}

// GetAttemptClock returns the clock and progress of one of the student's attempts (404 when it is not theirs).
func GetAttemptClock(ctx context.Context, userID, attemptID uint) (*models.AttemptClock, error) {
	params := []db.OrderedParam{
		{Name: "p_tta_id", Value: attemptID},
		{Name: "p_usr_id", Value: userID},
		{Name: "p_grace_seconds", Value: AttemptGraceSeconds()},
	}
	var clock *models.AttemptClock
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_attempt_clock", params, &clock, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to get attempt: %w", err)
	}
	if clock == nil {
		return nil, questionError(http.StatusNotFound, "attempt_not_found", "Attempt not found", nil)
	}
	if clock.AnsweredQstIDs == nil {
		clock.AnsweredQstIDs = []uint{}
	}
	return clock, nil
}

// SubmitAnswer grades and stores one answer. A finished attempt is 409 attempt_finished, one past its limit
// plus grace 409 time_expired, a second answer to the same question 409 duplicate_answer.
func SubmitAnswer(ctx context.Context, userID, attemptID uint, req models.SubmitAnswerRequest) (*models.SubmitAnswerResult, error) {
	if err := ValidateAnswerPicks(req.SelectedOptionIndices); err != nil {
		return nil, err
	}
	metadata := fmt.Sprintf(`{"selected_option_indices":%s}`, intListJSON(req.SelectedOptionIndices))
	var (
		isCorrect bool
		rawScore  float64
		answerID  int
	)
	params := []db.OrderedParam{
		{Name: "p_tta_id", Value: attemptID},
		{Name: "p_usr_id", Value: userID},
		{Name: "p_qst_id", Value: req.QuestionID},
		{Name: "p_answer_metadata", Value: metadata},
		{Name: "p_time_spent_seconds", Value: req.TimeSpentSeconds},
		{Name: "p_grace_seconds", Value: AttemptGraceSeconds()},
	}
	out := map[string]interface{}{"out_is_correct": &isCorrect, "out_raw_score": &rawScore, "out_answer_id": &answerID}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_submit_answer", params, out); err != nil {
		return nil, fmt.Errorf("failed to submit answer: %w", MapQuestionDBError(err))
	}
	return &models.SubmitAnswerResult{AnswerID: uint(answerID), IsCorrect: isCorrect, RawScore: rawScore}, nil
}

func intListJSON(v []int) string {
	s := "["
	for i, n := range v {
		if i > 0 {
			s += ","
		}
		s += fmt.Sprint(n)
	}
	return s + "]"
}

// FinishAttempt closes an attempt and grades it (single shot). Past limit + grace it is closed as timed out,
// and may then have no answers (score 0).
func FinishAttempt(ctx context.Context, userID, attemptID uint) (*models.FinishAttemptResult, error) {
	var (
		score, total, answered int
		passed, timedOut       bool
	)
	params := []db.OrderedParam{
		{Name: "p_tta_id", Value: attemptID},
		{Name: "p_usr_id", Value: userID},
		{Name: "p_grace_seconds", Value: AttemptGraceSeconds()},
	}
	out := map[string]interface{}{
		"p_total_score": &score, "p_total_questions": &total, "p_questions_answered": &answered,
		"p_passed": &passed, "p_timed_out": &timedOut,
	}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_finish_attempt", params, out); err != nil {
		return nil, fmt.Errorf("failed to finish attempt: %w", MapQuestionDBError(err))
	}
	return &models.FinishAttemptResult{
		AttemptID: attemptID, TotalScore: score, TotalQuestions: total, QuestionsAnswered: answered,
		Passed: passed, TimedOut: timedOut,
	}, nil
}

// GetAttemptResult returns the summary of the student's attempt and, once finished, the review with the
// right answers (404 when the attempt is not theirs).
func GetAttemptResult(ctx context.Context, userID, attemptID uint) (*models.AttemptResult, error) {
	params := []db.OrderedParam{{Name: "p_tta_id", Value: attemptID}, {Name: "p_usr_id", Value: userID}}
	var result *models.AttemptResult
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_attempt_result", params, &result, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to get attempt result: %w", err)
	}
	if result == nil {
		return nil, questionError(http.StatusNotFound, "attempt_not_found", "Attempt not found", nil)
	}
	if result.Review == nil {
		result.Review = []models.AttemptReviewItem{}
	}
	return result, nil
}

// GetMyAttempts lists the student's attempts, newest first; testID 0 = every test.
func GetMyAttempts(ctx context.Context, userID, testID uint, page, pageSize int) (*models.AttemptListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	var test interface{}
	if testID > 0 {
		test = testID
	}
	params := []db.OrderedParam{
		{Name: "p_usr_id", Value: userID},
		{Name: "p_tst_id", Value: test},
		{Name: "p_limit", Value: pageSize},
		{Name: "p_offset", Value: (page - 1) * pageSize},
	}
	var result models.AttemptListResult
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_my_attempts", params, &result, db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to list attempts: %w", err)
	}
	if result.Items == nil {
		result.Items = []models.AttemptSummary{}
	}
	return &result, nil
}
