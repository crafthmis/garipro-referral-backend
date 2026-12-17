package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"referral.garipro.com/models"
)

// QuestionFieldError is one problem with a payload, keyed by the field the editor shows.
type QuestionFieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type questionFieldErrors []QuestionFieldError

func (f *questionFieldErrors) add(field, message string) {
	*f = append(*f, QuestionFieldError{Field: field, Message: message})
}

func (f questionFieldErrors) asError(message string) error {
	if len(f) == 0 {
		return nil
	}
	return questionError(http.StatusBadRequest, "validation_failed", message,
		map[string]any{"fields": []QuestionFieldError(f)})
}

var (
	validLicenceCategories = map[string]bool{
		models.LicenceCategoryA: true, models.LicenceCategoryATaxi: true, models.LicenceCategoryB1: true,
		models.LicenceCategoryB2: true, models.LicenceCategoryC: true,
	}
	validQuestionTypes = map[string]bool{models.QuestionTypeGeneral: true, models.QuestionTypeSign: true}
	validDifficulties  = map[string]bool{"easy": true, "medium": true, "hard": true}
	validTestTypes     = map[string]bool{models.TestTypeLessonQuiz: true, models.TestTypePractice: true}
	validStatuses      = map[string]bool{models.StatusDraft: true, models.StatusPublished: true, models.StatusUnpublished: true}
)

const (
	maxQuestionOptions   = 10
	maxQuestionTextRunes = 1000
	maxExplanationRunes  = 2000
	maxAnswerPicks       = 20
	maxTestTimeMinutes   = 600
)

// NormalizeLicenceCategory turns what a client typed into the stored code: trimmed, upper case, spaces
// and dashes become an underscore ("a taxi" -> "A_TAXI"). It does not check that the code exists.
func NormalizeLicenceCategory(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "_", "-", "_").Replace(s)
	return s
}

// IsValidLicenceCategory reports whether code is one of A, A_TAXI, B1, B2, C.
func IsValidLicenceCategory(code string) bool { return validLicenceCategories[code] }

// IsValidListStatus reports whether s is a status a list may filter by.
func IsValidListStatus(s string) bool { return validStatuses[s] }

// ValidateQuestion checks a question payload before it reaches the database and returns the metadata to
// store (topics default to ["General"] on create).
//
// partial is true for an update: licenceCategory and questionType are checked only when not empty, name
// likewise, and data and metadata only when present. A create (partial false) needs all of them and a data
// object. The returned error is a *QuestionError (400 validation_failed with data.fields).
func ValidateQuestion(licenceCategory, questionType, name string, data, metadata json.RawMessage, partial bool) (json.RawMessage, error) {
	var errs questionFieldErrors

	if licenceCategory != "" || !partial {
		if !IsValidLicenceCategory(licenceCategory) {
			errs.add("licence_category", "Choose a licence category: A, A taxi, B1, B2 or C")
		}
	}
	if questionType != "" || !partial {
		if !validQuestionTypes[questionType] {
			errs.add("question_type", fmt.Sprintf("Unknown question type %q", questionType))
		}
	}
	if name != "" || !partial {
		trimmed := strings.TrimSpace(name)
		switch {
		case trimmed == "":
			errs.add("name", "Give the question a name")
		case utf8.RuneCountInString(trimmed) > 255:
			errs.add("name", "The name must be 255 characters or fewer")
		}
	}

	hasData := len(data) > 0 && string(data) != "null"
	if hasData || !partial {
		var obj map[string]any
		switch {
		case !hasData:
			errs.add("data", "The question has no content")
		case json.Unmarshal(data, &obj) != nil || obj == nil:
			errs.add("data", "The question content must be an object")
		default:
			validateChoiceData(obj, questionType == models.QuestionTypeSign, &errs)
		}
	}

	normalized := metadata
	hasMeta := len(metadata) > 0 && string(metadata) != "null"
	if hasMeta {
		var meta map[string]any
		if err := json.Unmarshal(metadata, &meta); err != nil || meta == nil {
			errs.add("metadata", "The question details must be an object")
		} else {
			validateQuestionMetadata(meta, &errs)
			if !partial {
				if list, ok := meta["topics"].([]any); !ok || len(list) == 0 {
					meta["topics"] = []any{"General"}
					if raw, err := json.Marshal(meta); err == nil {
						normalized = raw
					}
				}
			}
		}
	} else if !partial {
		normalized = json.RawMessage(`{"topics":["General"]}`)
	}

	if err := errs.asError("The question needs a few changes before it can be saved"); err != nil {
		return nil, err
	}
	return normalized, nil
}

func validateQuestionMetadata(meta map[string]any, errs *questionFieldErrors) {
	if v, ok := meta["difficulty"]; ok && v != nil {
		s, isString := v.(string)
		if !isString || !validDifficulties[strings.ToLower(s)] {
			errs.add("metadata.difficulty", "Difficulty must be Easy, Medium or Hard")
		}
	}
	if v, ok := meta["topics"]; ok && v != nil {
		if _, isList := v.([]any); !isList {
			errs.add("metadata.topics", "Topics must be a list")
		}
	}
	if v, ok := meta["topic"]; ok && v != nil {
		if _, isString := v.(string); !isString {
			errs.add("metadata.topic", "Topic must be text")
		}
	}
}

func questionHasText(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

// validateChoiceData checks the question shape: text, 2 to 10 options each with content, at least one
// correct. A sign question also needs the sign image (data.imagePath); its options may carry an image
// instead of text. An optional explanation is shown after the attempt.
func validateChoiceData(d map[string]any, sign bool, errs *questionFieldErrors) {
	switch text, _ := d["questionText"].(string); {
	case strings.TrimSpace(text) == "":
		errs.add("data.questionText", "Write the question")
	case utf8.RuneCountInString(text) > maxQuestionTextRunes:
		errs.add("data.questionText", fmt.Sprintf("The question must be %d characters or fewer", maxQuestionTextRunes))
	}
	if sign && !questionHasText(d["imagePath"]) {
		errs.add("data.imagePath", "Add the road sign image")
	}
	if v, ok := d["explanation"]; ok && v != nil {
		s, isString := v.(string)
		if !isString || utf8.RuneCountInString(s) > maxExplanationRunes {
			errs.add("data.explanation", fmt.Sprintf("The explanation must be text of %d characters or fewer", maxExplanationRunes))
		}
	}

	options, _ := d["options"].([]any)
	if len(options) < 2 {
		errs.add("data.options", "Add at least two options")
	}
	if len(options) > maxQuestionOptions {
		errs.add("data.options", fmt.Sprintf("Add %d options at most", maxQuestionOptions))
	}
	correct := 0
	for i, o := range options {
		om, ok := o.(map[string]any)
		if !ok {
			errs.add(fmt.Sprintf("data.options[%d]", i), "This option is not valid")
			continue
		}
		if !questionHasText(om["text"]) && !(sign && questionHasText(om["imagePath"])) {
			errs.add(fmt.Sprintf("data.options[%d].text", i), fmt.Sprintf("Option %d needs text", i+1))
		}
		if b, _ := om["isCorrect"].(bool); b {
			correct++
		}
	}
	if len(options) >= 2 && correct == 0 {
		errs.add("data.options", "Mark at least one option as correct")
	}
}

// ValidateTest checks a test header. partial is true for an update (only the given fields are checked).
func ValidateTest(licenceCategory, testType, title string, lessonID *uint, timeLimit, passMark *int, partial bool) error {
	var errs questionFieldErrors
	if !partial {
		if !IsValidLicenceCategory(licenceCategory) {
			errs.add("licence_category", "Choose a licence category: A, A taxi, B1, B2 or C")
		}
		switch {
		case !validTestTypes[testType]:
			errs.add("test_type", "Test type must be lesson_quiz or practice")
		case testType == models.TestTypeLessonQuiz && lessonID == nil:
			errs.add("lesson_id", "A lesson quiz needs a lesson")
		case testType == models.TestTypePractice && lessonID != nil:
			errs.add("lesson_id", "A practice test is not tied to a lesson")
		}
	}
	if title != "" || !partial {
		trimmed := strings.TrimSpace(title)
		switch {
		case trimmed == "":
			errs.add("title", "Give the test a title")
		case utf8.RuneCountInString(trimmed) > 255:
			errs.add("title", "The title must be 255 characters or fewer")
		}
	}
	if timeLimit != nil && (*timeLimit < 1 || *timeLimit > maxTestTimeMinutes) {
		errs.add("time_limit_minutes", fmt.Sprintf("The time limit must be between 1 and %d minutes", maxTestTimeMinutes))
	}
	if passMark != nil && (*passMark < 0 || *passMark > 100) {
		errs.add("pass_mark", "The pass mark must be between 0 and 100")
	}
	return errs.asError("The test needs a few changes before it can be saved")
}

// ValidateAnswerPicks checks the option positions a student sent: at least one, no duplicates, none
// negative, at most 20. Positions beyond the question's options are ignored by the database.
func ValidateAnswerPicks(picks []int) error {
	var errs questionFieldErrors
	seen := map[int]bool{}
	switch {
	case len(picks) == 0:
		errs.add("selected_option_indices", "Pick at least one option")
	case len(picks) > maxAnswerPicks:
		errs.add("selected_option_indices", "Too many options picked")
	default:
		for _, p := range picks {
			if p < 0 {
				errs.add("selected_option_indices", "Option positions start at 0")
				break
			}
			if seen[p] {
				errs.add("selected_option_indices", "The same option was picked twice")
				break
			}
			seen[p] = true
		}
	}
	return errs.asError("The answer needs a few changes")
}

// NormalizeQuestionSearch trims a search box. Under 2 characters means no search (empty result);
// over 100 is refused (second result true).
func NormalizeQuestionSearch(s string) (text string, tooLong bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n > 100 {
		return "", true
	}
	if n < 2 {
		return "", false
	}
	return s, false
}

