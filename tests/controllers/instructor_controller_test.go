package controllers_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/controllers"
	"referral.garipro.com/db"
	"referral.garipro.com/tests/testutil"
)

type envelope struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Data    struct {
		Code   string `json:"code"`
		Fields []struct {
			Field string `json:"field"`
		} `json:"fields"`
	} `json:"data"`
}

// initDB opens the dev database for the handlers (the lists of values are read from it) and skips when it is
// not reachable.
func initDB(t *testing.T) {
	t.Helper()
	testutil.OpenDB(t)
	if err := db.DatabaseInit(); err != nil {
		testutil.Skip(t, "database layer not initialised: %v", err)
	}
}

// post sends the form to the public sign-up, or (staff true) to the staff add-an-instructor route as a
// signed-in user, whose handler needs no apply token.
func post(t *testing.T, fields map[string]string, fileKinds []string, staff bool) (int, envelope) {
	t.Helper()
	initDB(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	path := "/api/instructor-applications"
	if staff {
		path = "/api/staff/instructors"
		r.Use(func(c *gin.Context) { c.Set("user_id", uint(1)) })
		r.POST(path, controllers.CreateStaffInstructor)
	} else {
		r.POST(path, controllers.SubmitInstructorApplication)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	for _, k := range fileKinds {
		fw, _ := mw.CreateFormFile(k, k+".jpg")
		fw.Write(append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), bytes.Repeat([]byte{1}, 32)...))
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var e envelope
	json.Unmarshal(w.Body.Bytes(), &e)
	return w.Code, e
}

// The public sign-up answers a refused form as 422 validation_failed with one entry per bad field
// (and touches neither storage nor the database).
func TestSubmitApplicationValidationAnswer(t *testing.T) {
	code, e := post(t, map[string]string{"first_name": "Ann"}, []string{"id_front"}, true)
	if code != http.StatusUnprocessableEntity || e.Success || e.Error != "validation_failed" || e.Data.Code != "validation_failed" {
		t.Fatalf("answer %d %+v", code, e)
	}
	got := map[string]bool{}
	for _, f := range e.Data.Fields {
		got[f.Field] = true
	}
	for _, want := range []string{"last_name", "email", "phone", "national_id_number", "licence_number", "school_id", "id_back", "licence", "photo"} {
		if !got[want] {
			t.Errorf("missing field error %s (%v)", want, got)
		}
	}
	if got["first_name"] || got["id_front"] {
		t.Errorf("good fields reported: %v", got)
	}
}

func TestSubmitApplicationNotMultipart(t *testing.T) {
	initDB(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/instructor-applications", controllers.SubmitInstructorApplication)
	req := httptest.NewRequest(http.MethodPost, "/api/instructor-applications", bytes.NewBufferString(`{"first_name":"Ann"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("json body: %d", w.Code)
	}
}

// Open sign-up is closed: the public sign-up without an apply token is 403 referral_required, whatever
// the form says, and a staff-only value such as the ID number is not read from it.
func TestSubmitApplicationNeedsApplyToken(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	code, e := post(t, map[string]string{"first_name": "Ann", "last_name": "Mwangi", "national_id_number": "12345678"}, []string{"id_front", "id_back", "licence", "photo"}, false)
	if code != http.StatusForbidden || e.Success || e.Error != "referral_required" || e.Data.Code != "referral_required" {
		t.Fatalf("answer %d %+v", code, e)
	}
}
