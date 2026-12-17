package services_test

import (
	"testing"

	"referral.garipro.com/services"
)

func TestGradeChoiceAnswer(t *testing.T) {
	// options: 0 right, 1 wrong, 2 right, 3 wrong
	correct := []bool{true, false, true, false}
	cases := []struct {
		name      string
		picked    []int
		score     float64
		isCorrect bool
	}{
		{"exact set", []int{0, 2}, 100, true},
		{"half right", []int{0}, 50, false},
		{"right and wrong cancel", []int{0, 1}, 0, false},
		{"all right plus one wrong", []int{0, 2, 1}, 50, false},
		{"only wrong", []int{1}, 0, false},
		{"every option ticked", []int{0, 1, 2, 3}, 0, false},
		{"out of range and repeats ignored", []int{0, 0, 2, 9, -1}, 100, true},
		{"nothing picked", nil, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			score, ok := services.GradeChoiceAnswer(correct, c.picked)
			if score != c.score || ok != c.isCorrect {
				t.Fatalf("got %v %v, want %v %v", score, ok, c.score, c.isCorrect)
			}
		})
	}
}

func TestGradeChoiceAnswerSingleChoiceAndRounding(t *testing.T) {
	if s, ok := services.GradeChoiceAnswer([]bool{false, true, false}, []int{1}); s != 100 || !ok {
		t.Fatalf("single correct: %v %v", s, ok)
	}
	if s, _ := services.GradeChoiceAnswer([]bool{true, true, true, false, false}, []int{0}); s != 33.33 {
		t.Fatalf("one of three = %v, want 33.33", s)
	}
	if s, ok := services.GradeChoiceAnswer([]bool{false, false}, []int{0}); s != 0 || ok {
		t.Fatal("a question with no correct option scores 0")
	}
}

func TestAttemptTotalScoreAndPass(t *testing.T) {
	if got := services.AttemptTotalScore([]float64{100, 50}, 4); got != 38 { // 150/4 = 37.5 -> 38
		t.Fatalf("got %d", got)
	}
	if got := services.AttemptTotalScore(nil, 5); got != 0 {
		t.Fatalf("unanswered = %d", got)
	}
	if got := services.AttemptTotalScore([]float64{100}, 0); got != 0 {
		t.Fatalf("no questions = %d", got)
	}
	if !services.AttemptPassed(70, 70) || services.AttemptPassed(69, 70) {
		t.Fatal("pass mark is inclusive")
	}
}

func TestAttemptGraceSeconds(t *testing.T) {
	t.Setenv("ATTEMPT_TIME_GRACE_SECONDS", "")
	if services.AttemptGraceSeconds() != 60 {
		t.Fatal("default is 60")
	}
	t.Setenv("ATTEMPT_TIME_GRACE_SECONDS", "15")
	if services.AttemptGraceSeconds() != 15 {
		t.Fatal("env value")
	}
	t.Setenv("ATTEMPT_TIME_GRACE_SECONDS", "-3")
	if services.AttemptGraceSeconds() != 60 {
		t.Fatal("negative falls back")
	}
}
