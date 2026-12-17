package services

import (
	"math"
	"os"
	"strconv"
)

// GradeChoiceAnswer mirrors the grading in spo_submit_answer (db/schema/student_answers/652) so the rule is
// documented and tested without a database. correct[i] says whether option i is a correct option; picked
// holds the 0-based positions the student ticked (out-of-range and repeated positions are ignored).
//
// right = correct options picked, wrong = incorrect options picked.
// score = 100 * max(0, right - wrong) / correctTotal, rounded to 2 decimals; ticking every option scores 0;
// a question with no correct option scores 0. isCorrect is true only when every correct option was picked
// and no wrong one. The database is the source of truth: change both together.
func GradeChoiceAnswer(correct []bool, picked []int) (score float64, isCorrect bool) {
	seen := map[int]bool{}
	right, wrong, total := 0, 0, 0
	for _, c := range correct {
		if c {
			total++
		}
	}
	for _, p := range picked {
		if p < 0 || p >= len(correct) || seen[p] {
			continue
		}
		seen[p] = true
		if correct[p] {
			right++
		} else {
			wrong++
		}
	}
	if len(correct) > 0 && right+wrong >= len(correct) {
		return 0, false
	}
	if total == 0 {
		return 0, false
	}
	net := right - wrong
	if net < 0 {
		net = 0
	}
	score = math.Round(100*float64(net)/float64(total)*100) / 100
	return score, right == total && wrong == 0
}

// AttemptTotalScore mirrors spo_finish_attempt: the rounded average of the per-question scores over every
// question of the test; a question that was not answered counts 0.
func AttemptTotalScore(rawScores []float64, totalQuestions int) int {
	if totalQuestions <= 0 {
		return 0
	}
	sum := 0.0
	for _, s := range rawScores {
		sum += s
	}
	return int(math.Round(sum / float64(totalQuestions)))
}

// AttemptPassed reports whether a total score reaches the test's pass mark (a percentage).
func AttemptPassed(totalScore, passMark int) bool { return totalScore >= passMark }

// AttemptGraceSeconds is how long after its time limit an attempt still takes answers
// (ATTEMPT_TIME_GRACE_SECONDS, default 60, never negative).
func AttemptGraceSeconds() int {
	if v := os.Getenv("ATTEMPT_TIME_GRACE_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return 60
}
