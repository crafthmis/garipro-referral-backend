package services

import (
	"strings"
	"unicode/utf8"

	"referral.garipro.com/auth"
	"referral.garipro.com/models"
)

// Limits shared with the procedures.
const (
	PersonNameMax   = 100
	BranchTextMax   = 150
	ReasonMax       = 500
	SourceMax       = 300
	SearchTextMin   = 2
	SearchTextMax   = 100
	fileLinkSeconds = 300
)

type fieldList []InstructorFieldError

func (l *fieldList) add(field, msg string) {
	*l = append(*l, InstructorFieldError{Field: field, Message: msg})
}

func (l fieldList) err() error {
	if len(l) == 0 {
		return nil
	}
	return instructorValidationError(l)
}

func checkPersonName(l *fieldList, field, label, value string) string {
	v := strings.TrimSpace(value)
	switch {
	case v == "":
		l.add(field, "The "+label+" is required")
	case utf8.RuneCountInString(v) > PersonNameMax:
		l.add(field, "The "+label+" is too long (100 characters at most)")
	}
	return v
}

// checkEmail normalises an email (trim, lower case) and adds a field error when it is not one.
func checkEmail(l *fieldList, field, value string) string {
	v, isEmail, err := auth.NormalizeIdentifier(value)
	if err != nil || !isEmail {
		l.add(field, "Enter a valid email address")
		return ""
	}
	return v
}

// checkPhone normalises a phone number to +E.164 and adds a field error when it is not one.
func checkPhone(l *fieldList, field, value string) string {
	v, err := auth.NormalizePhone(value)
	if err != nil {
		l.add(field, "Enter a valid phone number")
		return ""
	}
	return v
}

func checkNationalID(l *fieldList, field, value string) string {
	v, msg := ValidateNationalID(value)
	if msg != "" {
		l.add(field, msg)
	}
	return v
}

func checkLicence(l *fieldList, field, value string) string {
	v, msg := ValidateLicenceNumber(value)
	if msg != "" {
		l.add(field, msg)
	}
	return v
}

func checkBranch(l *fieldList, value string) string {
	v := strings.TrimSpace(value)
	if utf8.RuneCountInString(v) > BranchTextMax {
		l.add("branch_text", "The branch is too long (150 characters at most)")
	}
	return v
}

// checkNewSchool validates a proposed school; prefix is "new_school_" for the multipart form and
// "new_school." for a JSON body.
func checkNewSchool(l *fieldList, prefix, name, town, county, licence string) {
	err := ValidateSchoolInput(name, town, county, licence)
	se, ok := AsSchoolError(err)
	if !ok {
		return
	}
	fields, _ := se.Data["fields"].([]SchoolFieldError)
	for _, f := range fields {
		l.add(prefix+strings.TrimSuffix(f.Field, "_number"), f.Message)
		if f.Field == "licence_number" {
			(*l)[len(*l)-1].Field = prefix + "licence_number"
		}
	}
}

// checkReason trims a reason and adds a field error when it is empty or over 500 characters.
func checkReason(l *fieldList, value string) string {
	v := strings.TrimSpace(value)
	switch {
	case v == "":
		l.add("reason", "Give a reason")
	case utf8.RuneCountInString(v) > ReasonMax:
		l.add("reason", "The reason is too long (500 characters at most)")
	}
	return v
}

// ApplicationCheck carries what ValidateApplication cannot read from the form itself: the document
// types (their mandatory set comes from the application_documents list) and where the identity comes
// from.
//   - Staff entry (FromReferral false): the ID type and number were checked against the ID type's
//     pattern by ValidateIdentity; NationalID and IDType are those results, IDProblem the refusal.
//     Email and phone are both required.
//   - From a referral (FromReferral true): the ID type, the ID number and the contacts the referral
//     carries are fixed by the database from the referral; the form values for them are ignored, so a
//     badly formed email or phone is dropped instead of refused, and the database requires the contact
//     the referral lacks.
type ApplicationCheck struct {
	Docs         []models.DocumentType
	FromReferral bool
	IDType       string
	NationalID   string
	IDProblem    *InstructorFieldError
}

// ValidateApplication normalises and checks the sign-up form and its files. It returns the values the
// procedures store (licence number normalised, email lower case, phone +E.164) or a 422
// InstructorError listing every bad field. A school is EITHER SchoolID OR NewSchoolName (+ county).
// Every mandatory document type must have a file; other files are optional.
func ValidateApplication(req models.SubmitApplicationRequest, chk ApplicationCheck) (*models.ApplicationInput, error) {
	var l fieldList
	in := &models.ApplicationInput{}
	in.FirstName = checkPersonName(&l, "first_name", "first name", req.FirstName)
	in.LastName = checkPersonName(&l, "last_name", "last name", req.LastName)
	if chk.FromReferral {
		var ignored fieldList
		if strings.TrimSpace(req.Email) != "" {
			in.Email = checkEmail(&ignored, "email", req.Email)
		}
		if strings.TrimSpace(req.Phone) != "" {
			in.Phone = checkPhone(&ignored, "phone", req.Phone)
		}
	} else {
		in.Email = checkEmail(&l, "email", req.Email)
		in.Phone = checkPhone(&l, "phone", req.Phone)
		in.IDType = chk.IDType
		in.NationalID = chk.NationalID
		if chk.IDProblem != nil {
			l.add(chk.IDProblem.Field, chk.IDProblem.Message)
		}
	}
	in.LicenceNumber = checkLicence(&l, "licence_number", req.LicenceNumber)
	in.BranchText = checkBranch(&l, req.BranchText)

	newName := strings.TrimSpace(req.NewSchoolName)
	switch {
	case req.SchoolID != 0 && newName != "":
		l.add("school_id", "Choose an existing school or add a new one, not both")
	case req.SchoolID == 0 && newName == "":
		l.add("school_id", "Choose your school or add it")
	case newName != "":
		checkNewSchool(&l, "new_school_", newName, req.NewSchoolTown, req.NewSchoolCounty, req.NewSchoolLicenceText)
		in.NewSchool = &models.NewSchoolInput{Name: newName, Town: strings.TrimSpace(req.NewSchoolTown),
			County: strings.TrimSpace(req.NewSchoolCounty), LicenceNumber: strings.TrimSpace(req.NewSchoolLicenceText)}
	default:
		in.SchoolID = req.SchoolID
	}

	for _, doc := range chk.Docs {
		if !doc.Mandatory {
			continue
		}
		f, ok := req.Files[doc.Code]
		if !ok || f.Reader == nil || f.Size <= 0 {
			l.add(doc.Code, "Attach "+doc.Name)
		}
	}
	if err := l.err(); err != nil {
		return nil, err
	}
	return in, nil
}

// ValidateReasonOnly checks a request that carries just a reason (reject).
func ValidateReasonOnly(reason string) (string, error) {
	var l fieldList
	v := checkReason(&l, reason)
	return v, l.err()
}

// NormalizeSearchText is the one search-box rule: trimmed; under 2 characters means no search ("");
// over 100 characters is a 422 on field q.
func NormalizeSearchText(q string) (string, error) {
	v := strings.TrimSpace(q)
	if utf8.RuneCountInString(v) > SearchTextMax {
		return "", singleFieldError("q", "The search text is too long (100 characters at most)")
	}
	if utf8.RuneCountInString(v) < SearchTextMin {
		return "", nil
	}
	return v, nil
}

// SearchExactValues derives the exact-match tests of a search text: the normalised email (text with an
// @), phone (+E.164), national ID and licence number. Each is nil when q cannot be that kind of value.
// The values are plain; the db layer encrypts them (p_q_email, p_q_phone, p_q_national_id_number,
// p_q_licence_number) so SQL compares ciphertext.
func SearchExactValues(q string) (email, phone, nationalID, licence any) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil, nil, nil
	}
	if strings.Contains(q, "@") {
		if v, isEmail, err := auth.NormalizeIdentifier(q); err == nil && isEmail {
			email = v
		}
		return email, nil, nil, nil
	}
	if v, err := auth.NormalizePhone(q); err == nil {
		phone = v
	}
	if v, msg := ValidateNationalID(q); msg == "" {
		nationalID = v
	}
	if v, msg := ValidateLicenceNumber(q); msg == "" {
		licence = v
	}
	return nil, phone, nationalID, licence
}

// validateSchoolChoice checks the school part of a JSON body: an existing school OR a proposal.
func validateSchoolChoice(l *fieldList, schoolID *uint, ns *models.NewSchoolInput) {
	if schoolID != nil && ns != nil {
		l.add("school_id", "Choose an existing school or add a new one, not both")
		return
	}
	if schoolID != nil && *schoolID == 0 {
		l.add("school_id", "Choose a school")
	}
	if ns != nil {
		checkNewSchool(l, "new_school.", ns.Name, ns.Town, ns.County, ns.LicenceNumber)
	}
}

// optString returns nil for a nil pointer, else the trimmed value.
func optString(p *string) any {
	if p == nil {
		return nil
	}
	return strings.TrimSpace(*p)
}

func optUint(p *uint) any {
	if p == nil {
		return nil
	}
	return *p
}

// newSchoolParams returns the four proposal parameters (nil when there is no proposal).
func newSchoolParams(ns *models.NewSchoolInput) (name, town, county, licence any) {
	if ns == nil {
		return nil, nil, nil, nil
	}
	return strings.TrimSpace(ns.Name), strings.TrimSpace(ns.Town), strings.TrimSpace(ns.County), strings.TrimSpace(ns.LicenceNumber)
}
