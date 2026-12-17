package services_test

import (
	"encoding/json"
	"testing"

	"referral.garipro.com/services"
)

const validChoice = `{"questionText":"What does a red light mean?","options":[{"text":"Stop","isCorrect":true},{"text":"Go"}],"explanation":"Red means stop."}`

func fieldsOf(t *testing.T, err error) map[string]bool {
	t.Helper()
	qe, ok := services.AsQuestionError(err)
	if !ok {
		t.Fatalf("want a QuestionError, got %v", err)
	}
	if qe.Status != 400 || qe.Code != "validation_failed" {
		t.Fatalf("want 400 validation_failed, got %d %s", qe.Status, qe.Code)
	}
	out := map[string]bool{}
	for _, f := range qe.Data["fields"].([]services.QuestionFieldError) {
		out[f.Field] = true
	}
	return out
}

func TestValidateQuestionAcceptsAGoodQuestionAndDefaultsTopics(t *testing.T) {
	meta, err := services.ValidateQuestion("B2", "general", "Red light", json.RawMessage(validChoice), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(meta) != `{"topics":["General"]}` {
		t.Fatalf("metadata = %s", meta)
	}
}

func TestValidateQuestionRejectsBadInput(t *testing.T) {
	cases := []struct {
		name, licence, qtype, title, data, field string
	}{
		{"unknown category", "Z", "general", "x", validChoice, "licence_category"},
		{"unknown type", "B2", "driving", "x", validChoice, "question_type"},
		{"blank name", "B2", "general", "  ", validChoice, "name"},
		{"no text", "B2", "general", "x", `{"options":[{"text":"a","isCorrect":true},{"text":"b"}]}`, "data.questionText"},
		{"one option", "B2", "general", "x", `{"questionText":"q","options":[{"text":"a","isCorrect":true}]}`, "data.options"},
		{"no correct", "B2", "general", "x", `{"questionText":"q","options":[{"text":"a"},{"text":"b"}]}`, "data.options"},
		{"blank option", "B2", "general", "x", `{"questionText":"q","options":[{"text":" ","isCorrect":true},{"text":"b"}]}`, "data.options[0].text"},
		{"sign without image", "B2", "sign", "x", validChoice, "data.imagePath"},
		{"data not object", "B2", "general", "x", `[1]`, "data"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := services.ValidateQuestion(c.licence, c.qtype, c.title, json.RawMessage(c.data), nil, false)
			if !fieldsOf(t, err)[c.field] {
				t.Fatalf("want an error on %s", c.field)
			}
		})
	}
}

func TestValidateQuestionSignOptionMayBeAnImage(t *testing.T) {
	data := `{"questionText":"What is this sign?","imagePath":"signs/stop.png","options":[{"imagePath":"a.png","isCorrect":true},{"text":"Yield"}]}`
	if _, err := services.ValidateQuestion("A", "sign", "Stop sign", json.RawMessage(data), nil, false); err != nil {
		t.Fatal(err)
	}
}

func TestValidateQuestionPartialSkipsAbsentParts(t *testing.T) {
	if _, err := services.ValidateQuestion("", "general", "", nil, nil, true); err != nil {
		t.Fatalf("an update with only a type should pass: %v", err)
	}
	if _, err := services.ValidateQuestion("", "general", "", json.RawMessage(`{"questionText":""}`), nil, true); err == nil {
		t.Fatal("a present but invalid data must fail")
	}
}

func TestValidateQuestionMetadata(t *testing.T) {
	_, err := services.ValidateQuestion("B2", "general", "x", json.RawMessage(validChoice), json.RawMessage(`{"difficulty":"insane","topics":"road"}`), false)
	f := fieldsOf(t, err)
	if !f["metadata.difficulty"] || !f["metadata.topics"] {
		t.Fatalf("fields = %v", f)
	}
}

func TestNormalizeLicenceCategory(t *testing.T) {
	for in, want := range map[string]string{"a taxi": "A_TAXI", " b2 ": "B2", "A-Taxi": "A_TAXI", "c": "C"} {
		if got := services.NormalizeLicenceCategory(in); got != want || !services.IsValidLicenceCategory(got) {
			t.Errorf("%q -> %q (want %q)", in, got, want)
		}
	}
	if services.IsValidLicenceCategory("D") {
		t.Error("D is not a category")
	}
}

func TestValidateAnswerPicks(t *testing.T) {
	if err := services.ValidateAnswerPicks([]int{0, 2}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]int{nil, {}, {-1}, {1, 1}, make([]int, 21)} {
		if err := services.ValidateAnswerPicks(bad); err == nil {
			t.Errorf("%v should be refused", bad)
		}
	}
}

func TestValidateTest(t *testing.T) {
	lesson := uint(3)
	limit, mark, badMark := 20, 70, 101
	if err := services.ValidateTest("B2", "lesson_quiz", "Lesson 1", &lesson, &limit, &mark, false); err != nil {
		t.Fatal(err)
	}
	if err := services.ValidateTest("B2", "practice", "Mock", nil, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	if fieldsOf(t, services.ValidateTest("B2", "lesson_quiz", "x", nil, nil, nil, false))["lesson_id"] != true {
		t.Error("a lesson quiz needs a lesson")
	}
	if fieldsOf(t, services.ValidateTest("B2", "practice", "x", &lesson, nil, nil, false))["lesson_id"] != true {
		t.Error("a practice test has no lesson")
	}
	if fieldsOf(t, services.ValidateTest("B2", "practice", "x", nil, nil, &badMark, false))["pass_mark"] != true {
		t.Error("pass mark above 100")
	}
}

func TestNormalizeQuestionSearch(t *testing.T) {
	if s, long := services.NormalizeQuestionSearch(" a "); s != "" || long {
		t.Errorf("one character is no search, got %q %v", s, long)
	}
	if s, _ := services.NormalizeQuestionSearch("  stop sign "); s != "stop sign" {
		t.Errorf("got %q", s)
	}
	long := make([]byte, 101)
	for i := range long {
		long[i] = 'a'
	}
	if _, tooLong := services.NormalizeQuestionSearch(string(long)); !tooLong {
		t.Error("101 characters must be refused")
	}
}
