package services_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

func upload(b []byte) models.UploadFile {
	return models.UploadFile{Name: "f", Size: int64(len(b)), Reader: bytes.NewReader(b)}
}

func goodRequest() models.SubmitApplicationRequest {
	return models.SubmitApplicationRequest{
		ApplicationForm: models.ApplicationForm{FirstName: " Ann ", LastName: "Mwangi", Email: " Ann@Example.COM ", Phone: "0712 345 678",
			NationalIDNumber: "12 345 678", LicenceNumber: "ab/12 34", SchoolID: 4},
		Files: map[string]models.UploadFile{"id_front": upload(jpegBytes), "id_back": upload(jpegBytes), "licence": upload(pdfBytes), "photo": upload(pngBytes)},
	}
}

func instructorFields(t *testing.T, err error) map[string]bool {
	t.Helper()
	ie, ok := services.AsInstructorError(err)
	if !ok || ie.Status != 422 || ie.Code != "validation_failed" {
		t.Fatalf("want 422 validation_failed, got %v", err)
	}
	out := map[string]bool{}
	for _, f := range ie.Data["fields"].([]services.InstructorFieldError) {
		out[f.Field] = true
	}
	return out
}

// testDocs are the four seeded application documents (the real rules are read from the list).
var testDocs = []models.DocumentType{
	{Code: "id_front", Name: "ID front", DocumentTypeMetadata: models.DocumentTypeMetadata{Mandatory: true, MaxBytes: 5242880, Formats: []string{"jpeg", "png", "pdf"}}},
	{Code: "id_back", Name: "ID back", DocumentTypeMetadata: models.DocumentTypeMetadata{Mandatory: true, MaxBytes: 5242880, Formats: []string{"jpeg", "png", "pdf"}}},
	{Code: "licence", Name: "Instructor licence", DocumentTypeMetadata: models.DocumentTypeMetadata{Mandatory: true, MaxBytes: 5242880, Formats: []string{"jpeg", "png", "pdf"}}},
	{Code: "photo", Name: "Photo", DocumentTypeMetadata: models.DocumentTypeMetadata{Mandatory: true, ImageOnly: true, MaxBytes: 5242880, Formats: []string{"jpeg", "png"}}},
}

func staffCheck() services.ApplicationCheck {
	return services.ApplicationCheck{Docs: testDocs, IDType: "national_id", NationalID: "12345678"}
}

func TestValidateApplicationNormalises(t *testing.T) {
	in, err := services.ValidateApplication(goodRequest(), staffCheck())
	if err != nil {
		t.Fatalf("good request refused: %v", err)
	}
	if in.FirstName != "Ann" || in.Email != "ann@example.com" || in.Phone != "+254712345678" || in.NationalID != "12345678" ||
		in.LicenceNumber != "AB1234" || in.SchoolID != 4 || in.NewSchool != nil {
		t.Errorf("normalised input: %+v", in)
	}
}

func TestValidateApplicationFieldErrors(t *testing.T) {
	req := goodRequest()
	req.FirstName, req.Email, req.Phone, req.NationalIDNumber, req.LicenceNumber = "", "not-an-email", "12", "ab", "!!"
	req.Files = map[string]models.UploadFile{"id_front": upload(jpegBytes)}
	bad := staffCheck()
	bad.NationalID, bad.IDProblem = "AB", &services.InstructorFieldError{Field: "national_id_number", Message: "not valid"}
	f := instructorFields(t, func() error { _, err := services.ValidateApplication(req, bad); return err }())
	for _, want := range []string{"first_name", "email", "phone", "national_id_number", "licence_number", "id_back", "licence", "photo"} {
		if !f[want] {
			t.Errorf("missing field error %s", want)
		}
	}
	if f["id_front"] || f["last_name"] {
		t.Error("a good field was reported")
	}

	both := goodRequest()
	both.NewSchoolName, both.NewSchoolCounty = "New School", "047"
	if !instructorFields(t, func() error { _, err := services.ValidateApplication(both, staffCheck()); return err }())["school_id"] {
		t.Error("school and proposal together must be refused")
	}
	none := goodRequest()
	none.SchoolID = 0
	if !instructorFields(t, func() error { _, err := services.ValidateApplication(none, staffCheck()); return err }())["school_id"] {
		t.Error("no school must be refused")
	}
	prop := goodRequest()
	prop.SchoolID, prop.NewSchoolName, prop.NewSchoolCounty = 0, "New School", ""
	if !instructorFields(t, func() error { _, err := services.ValidateApplication(prop, staffCheck()); return err }())["new_school_county"] {
		t.Error("a proposal needs a county")
	}
	prop.NewSchoolCounty = "047"
	in, err := services.ValidateApplication(prop, staffCheck())
	if err != nil || in.NewSchool == nil || in.NewSchool.Name != "New School" {
		t.Errorf("good proposal: %v %+v", err, in)
	}
	branch := goodRequest()
	branch.BranchText = strings.Repeat("b", 151)
	if !instructorFields(t, func() error { _, err := services.ValidateApplication(branch, staffCheck()); return err }())["branch_text"] {
		t.Error("a 151 character branch must be refused")
	}
}

func TestSearchRules(t *testing.T) {
	if q, err := services.NormalizeSearchText(" a "); q != "" || err != nil {
		t.Errorf("one character: %q %v", q, err)
	}
	if q, _ := services.NormalizeSearchText("  ann  "); q != "ann" {
		t.Errorf("trim: %q", q)
	}
	if _, err := services.NormalizeSearchText(strings.Repeat("a", 101)); err == nil {
		t.Error("101 characters accepted")
	}
	e, p, n, l := services.SearchExactValues("Ann@Example.com")
	if e != "ann@example.com" || p != nil || n != nil || l != nil {
		t.Errorf("email: %v %v %v %v", e, p, n, l)
	}
	e, p, n, l = services.SearchExactValues("0712345678")
	if e != nil || p != "+254712345678" || n != "0712345678" || l != "0712345678" {
		t.Errorf("phone: %v %v %v %v", e, p, n, l)
	}
	e, p, n, l = services.SearchExactValues("ab/12 34")
	if e != nil || p != nil || n != nil || l != "AB1234" {
		t.Errorf("licence: %v %v %v %v", e, p, n, l)
	}
	e, p, n, l = services.SearchExactValues("Wanjiku")
	if e != nil || p != nil || n != "WANJIKU" || l != "WANJIKU" {
		t.Errorf("name: %v %v %v %v", e, p, n, l)
	}
}

func TestMapInstructorDBError(t *testing.T) {
	pg := func(code, msg, detail string) error { return &pgconn.PgError{Code: code, Message: msg, Detail: detail} }
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{pg("P0404", "application_not_found", ""), 404, "application_not_found"},
		{pg("P0404", "instructor_not_found", ""), 404, "instructor_not_found"},
		{pg("P0409", "application_not_pending", ""), 409, "application_not_pending"},
		{pg("P0409", "already_suspended", ""), 409, "already_suspended"},
		{pg("P0409", "not_suspended", ""), 409, "not_suspended"},
		{pg("P0409", "licence_taken", ""), 409, "licence_taken"},
		{pg("P0409", "contact_taken", "phone"), 409, "contact_taken"},
		{pg("P0422", "reason_required", ""), 422, "validation_failed"},
		{pg("P0422", "source_required", ""), 422, "validation_failed"},
		{pg("P0422", "files_required", "photo,licence"), 422, "validation_failed"},
		{pg("P0422", "no_change", ""), 422, "no_change"},
		{pg("P0404", "school_not_found", ""), 404, "school_not_found"},
		{pg("P0409", "school_merged", ""), 409, "school_merged"},
		{pg("22023", "invalid_county", ""), 422, "invalid_county"},
		{pg("P0422", "county_required", ""), 422, "county_required"},
	}
	for _, c := range cases {
		err := services.MapInstructorDBError(c.err)
		var status int
		var code string
		if ie, ok := services.AsInstructorError(err); ok {
			status, code = ie.Status, ie.Code
		} else if se, ok := services.AsSchoolError(err); ok {
			status, code = se.Status, se.Code
		}
		if status != c.status || code != c.code {
			t.Errorf("%v: got %d %s", c.err, status, code)
		}
	}
	ie, _ := services.AsInstructorError(services.MapInstructorDBError(pg("P0409", "contact_taken", "phone")))
	if ie.Data["field"] != "phone" || ie.Data["code"] != "contact_taken" {
		t.Errorf("contact_taken data: %v", ie.Data)
	}
	ie, _ = services.AsInstructorError(services.MapInstructorDBError(pg("P0409", "licence_taken", "")))
	if !strings.Contains(ie.Message, "support") {
		t.Errorf("licence_taken message: %q", ie.Message)
	}
	files := instructorFields(t, services.MapInstructorDBError(pg("P0422", "files_required", "photo,licence")))
	if !files["photo"] || !files["licence"] {
		t.Errorf("files_required fields: %v", files)
	}
	se, _ := services.AsSchoolError(services.MapSchoolDBError(pg("P0409", "school_exists", "17")))
	if se == nil || se.Status != 409 || se.Code != "school_exists" || se.Data["school_id"] != uint(17) {
		t.Errorf("school_exists: %+v", se)
	}
	if _, ok := services.AsSchoolError(services.MapSchoolDBError(pg("P0422", "reason_required", ""))); !ok {
		t.Error("school reason_required not mapped")
	}
}

func TestValidateSchoolEdit(t *testing.T) {
	name, blank, long := "New Name", " ", strings.Repeat("l", 51)
	if err := services.ValidateSchoolEdit(models.EditSchoolRequest{Reason: "typo", Name: &name}); err != nil {
		t.Errorf("good edit: %v", err)
	}
	err := services.ValidateSchoolEdit(models.EditSchoolRequest{Reason: " ", Name: &blank, County: &blank, LicenceNumber: &long})
	se, ok := services.AsSchoolError(err)
	if !ok || se.Code != "validation_failed" {
		t.Fatalf("bad edit: %v", err)
	}
	got := map[string]bool{}
	for _, f := range se.Data["fields"].([]services.SchoolFieldError) {
		got[f.Field] = true
	}
	for _, want := range []string{"reason", "name", "county", "licence_number"} {
		if !got[want] {
			t.Errorf("missing %s", want)
		}
	}
	empty := ""
	if err := services.ValidateSchoolEdit(models.EditSchoolRequest{Reason: "clear it", LicenceNumber: &empty}); err != nil {
		t.Errorf("a blank licence clears it: %v", err)
	}
}

func TestValidateApplicationFromReferral(t *testing.T) {
	// From a referral the ID and the contacts it carries are fixed by the database: nothing about them
	// is refused here, a bad form email is dropped, and a missing contact is left to the database.
	req := goodRequest()
	req.Email, req.Phone, req.NationalIDNumber = "not-an-email", "", ""
	chk := services.ApplicationCheck{Docs: testDocs, FromReferral: true}
	in, err := services.ValidateApplication(req, chk)
	if err != nil {
		t.Fatalf("referral form refused: %v", err)
	}
	if in.Email != "" || in.Phone != "" || in.NationalID != "" || in.IDType != "" {
		t.Errorf("referral input carries identity: %+v", in)
	}
	// The mandatory files still apply.
	req.Files = map[string]models.UploadFile{"id_front": upload(jpegBytes)}
	f := instructorFields(t, func() error { _, err := services.ValidateApplication(req, chk); return err }())
	if !f["id_back"] || !f["licence"] || !f["photo"] || f["id_front"] {
		t.Errorf("mandatory files: %v", f)
	}
}

func TestValidateApplicationOptionalDocument(t *testing.T) {
	// A document the list marks optional may be left out; a new mandatory one must be sent.
	docs := append([]models.DocumentType{}, testDocs...)
	docs[1].Mandatory = false
	docs = append(docs, models.DocumentType{Code: "extra", Name: "Extra proof", DocumentTypeMetadata: models.DocumentTypeMetadata{Mandatory: true, MaxBytes: 1000, Formats: []string{"pdf"}}})
	req := goodRequest()
	delete(req.Files, "id_back")
	chk := staffCheck()
	chk.Docs = docs
	f := instructorFields(t, func() error { _, err := services.ValidateApplication(req, chk); return err }())
	if f["id_back"] || !f["extra"] {
		t.Errorf("optional/mandatory handling: %v", f)
	}
}

func TestValidateIdentityPattern(t *testing.T) {
	const pattern = `^[A-Z0-9]{6,15}$`
	if n, msg := services.ValidateIdentityPattern(pattern, "Passport", "6 to 15 letters or digits", " ab 123 456 "); n != "AB123456" || msg != "" {
		t.Errorf("good passport: %q %q", n, msg)
	}
	if _, msg := services.ValidateIdentityPattern(pattern, "Passport", "6 to 15 letters or digits", "AB12"); !strings.Contains(msg, "Passport") || !strings.Contains(msg, "6 to 15") {
		t.Errorf("short passport: %q", msg)
	}
	if _, msg := services.ValidateIdentityPattern(pattern, "Passport", "", " "); !strings.Contains(msg, "required") {
		t.Errorf("empty: %q", msg)
	}
	if _, msg := services.ValidateIdentityPattern(pattern, "Passport", "", "AB-12345"); msg == "" {
		t.Error("a hyphen must not match the passport pattern")
	}
}
