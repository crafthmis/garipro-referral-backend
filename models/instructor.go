package models

import "io"

// Application and instructor statuses (docs/instructor_api.md). File kinds are the codes of the application_documents list.
const (
	ApplicationStatusPending  = "pending"
	ApplicationStatusApproved = "approved"
	ApplicationStatusRejected = "rejected"

	InstructorStatusActive    = "active"
	InstructorStatusSuspended = "suspended"
)

// ApplicationFile is a stored file of an application. The storage key never appears here.
type ApplicationFile struct {
	FileID    uint   `json:"file_id"`
	Kind      string `json:"kind"`
	FileName  string `json:"file_name"`
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
}

// NewSchoolInput is a school proposed in an application or a placement change.
type NewSchoolInput struct {
	Name          string `json:"name"`
	Town          string `json:"town"`
	County        string `json:"county"`
	LicenceNumber string `json:"licence_number"`
}

// ApplicationNewSchool is the proposed school of a stored application.
type ApplicationNewSchool struct {
	Name          string  `json:"name"`
	Town          string  `json:"town"`
	County        string  `json:"county"`
	CountyName    *string `json:"county_name"`
	LicenceNumber *string `json:"licence_number"`
}

// Application is an instructor application as staff and the instructor see it.
type Application struct {
	ApplicationID  uint                  `json:"application_id"`
	FirstName      string                `json:"first_name"`
	LastName       string                `json:"last_name"`
	Email          string                `json:"email"`
	Phone          string                `json:"phone"`
	IDType         *string               `json:"id_type"`
	IDTypeName     *string               `json:"id_type_name"`
	NationalID     string                `json:"national_id_number"`
	LicenceNumber  string                `json:"licence_number"`
	SchoolID       *uint                 `json:"school_id"`
	SchoolName     *string               `json:"school_name"`
	NewSchool      *ApplicationNewSchool `json:"new_school"`
	BranchText     *string               `json:"branch_text"`
	Status         string                `json:"status"`
	DecisionReason *string               `json:"decision_reason"`
	DecidedBy      *uint                 `json:"decided_by"`
	DecidedByName  *string               `json:"decided_by_name"`
	DecidedAt      *string               `json:"decided_at"`
	LinkedUsrID    *uint                 `json:"linked_usr_id"`
	Files          []ApplicationFile     `json:"files"`
	DateCreated    string                `json:"date_created"`
	LastUpdated    string                `json:"last_updated"`
}

// ApplicationEdit is one staff edit of a pending application (field names only).
type ApplicationEdit struct {
	EditedBy     uint     `json:"edited_by"`
	EditedByName *string  `json:"edited_by_name"`
	Reason       string   `json:"reason"`
	Fields       []string `json:"fields"`
	DateCreated  string   `json:"date_created"`
}

// ApplicationRelated is another application with the same national ID.
type ApplicationRelated struct {
	ApplicationID uint   `json:"application_id"`
	Status        string `json:"status"`
	DateCreated   string `json:"date_created"`
}

// ApplicationDetail is one application with its edits and the related applications.
type ApplicationDetail struct {
	Application
	Edits   []ApplicationEdit    `json:"edits"`
	Related []ApplicationRelated `json:"related"`
}

// ApplicationList is the staff list of applications.
type ApplicationList struct {
	Items  []Application `json:"items"`
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}

// Instructor is an approved instructor.
type Instructor struct {
	UsrID            uint    `json:"usr_id"`
	FirstName        string  `json:"first_name"`
	LastName         string  `json:"last_name"`
	Email            string  `json:"email"`
	Phone            string  `json:"phone"`
	IDType           *string `json:"id_type"`
	NationalID       string  `json:"national_id_number"`
	LicenceNumber    string  `json:"licence_number"`
	SchoolID         uint    `json:"school_id"`
	SchoolName       string  `json:"school_name"`
	SchoolCounty     *string `json:"school_county"`
	SchoolCountyName *string `json:"school_county_name"`
	BranchText       *string `json:"branch_text"`
	Status           string  `json:"status"`
	DateCreated      string  `json:"date_created"`
	LastUpdated      string  `json:"last_updated"`
}

// InstructorStatusEvent is one suspension or reinstatement.
type InstructorStatusEvent struct {
	Action      string  `json:"action"`
	Reason      string  `json:"reason"`
	Source      string  `json:"source"`
	ActedBy     uint    `json:"acted_by"`
	ActedByName *string `json:"acted_by_name"`
	DateCreated string  `json:"date_created"`
}

// PlacementChange is one change of school or branch.
type PlacementChange struct {
	OldSchoolID   uint    `json:"old_school_id"`
	OldSchoolName *string `json:"old_school_name"`
	NewSchoolID   uint    `json:"new_school_id"`
	NewSchoolName *string `json:"new_school_name"`
	OldBranchText *string `json:"old_branch_text"`
	NewBranchText *string `json:"new_branch_text"`
	ChangedBy     uint    `json:"changed_by"`
	ChangedByName *string `json:"changed_by_name"`
	Reason        *string `json:"reason"`
	DateCreated   string  `json:"date_created"`
}

// InstructorDetail is the staff view of one instructor.
type InstructorDetail struct {
	Instructor
	Applications     []Application           `json:"applications"`
	StatusEvents     []InstructorStatusEvent `json:"status_events"`
	PlacementChanges []PlacementChange       `json:"placement_changes"`
}

// MyInstructor is the instructor's own view (no status events).
type MyInstructor struct {
	Instructor
	Applications     []Application     `json:"applications"`
	PlacementChanges []PlacementChange `json:"placement_changes"`
}

// InstructorList is the staff list of instructors.
type InstructorList struct {
	Items  []Instructor `json:"items"`
	Total  int          `json:"total"`
	Limit  int          `json:"limit"`
	Offset int          `json:"offset"`
}

// ApplicationListRequest is the query of the staff applications list.
type ApplicationListRequest struct {
	Status string `form:"status"`
	Q      string `form:"q"`
	Limit  int    `form:"limit"`
	Offset int    `form:"offset"`
}

// InstructorListRequest is the query of the staff instructors list.
type InstructorListRequest struct {
	Status string `form:"status"`
	Q      string `form:"q"`
	Limit  int    `form:"limit"`
	Offset int    `form:"offset"`
}

// ApplicationForm holds the text fields of the sign-up (multipart/form-data).
type ApplicationForm struct {
	FirstName            string `form:"first_name"`
	LastName             string `form:"last_name"`
	Email                string `form:"email"`
	Phone                string `form:"phone"`
	IDType               string `form:"id_type"`
	NationalIDNumber     string `form:"national_id_number"`
	ApplyToken           string `form:"apply_token"`
	LicenceNumber        string `form:"licence_number"`
	BranchText           string `form:"branch_text"`
	SchoolID             uint   `form:"school_id"`
	NewSchoolName        string `form:"new_school_name"`
	NewSchoolTown        string `form:"new_school_town"`
	NewSchoolCounty      string `form:"new_school_county"`
	NewSchoolLicenceText string `form:"new_school_licence_number"`
}

// UploadFile is one uploaded file: the controller opens it and closes it after the call.
type UploadFile struct {
	Name   string
	Size   int64
	Reader io.Reader
}

// SubmitApplicationRequest is the sign-up with its files keyed by kind.
type SubmitApplicationRequest struct {
	ApplicationForm
	Files map[string]UploadFile
}

// ApplicationSubmitOutcome is what the database answers to a sign-up. UsrID is set only when staff
// added the instructor (the application was approved at once).
type ApplicationSubmitOutcome struct {
	ApplicationID uint
	Linked        bool
	UsrID         uint
}

// SubmitApplicationResult answers the public sign-up (201).
type SubmitApplicationResult struct {
	ApplicationID uint   `json:"application_id"`
	Status        string `json:"status"`
	Linked        bool   `json:"linked"`
}

// StaffInstructorResult answers POST /staff/instructors (201).
type StaffInstructorResult struct {
	ApplicationID uint   `json:"application_id"`
	UsrID         uint   `json:"usr_id"`
	Status        string `json:"status"`
}

// ApproveApplicationResult answers an approval.
type ApproveApplicationResult struct {
	ApplicationID uint   `json:"application_id"`
	Status        string `json:"status"`
	UsrID         uint   `json:"usr_id"`
	Linked        bool   `json:"linked"`
}

// RejectApplicationResult answers a rejection.
type RejectApplicationResult struct {
	ApplicationID uint   `json:"application_id"`
	Status        string `json:"status"`
}

// EditApplicationRequest is the body of PUT /staff/applications/:id (a nil field is kept).
type EditApplicationRequest struct {
	Reason           string          `json:"reason"`
	FirstName        *string         `json:"first_name"`
	LastName         *string         `json:"last_name"`
	Email            *string         `json:"email"`
	Phone            *string         `json:"phone"`
	NationalIDNumber *string         `json:"national_id_number"`
	LicenceNumber    *string         `json:"licence_number"`
	SchoolID         *uint           `json:"school_id"`
	NewSchool        *NewSchoolInput `json:"new_school"`
	BranchText       *string         `json:"branch_text"`
}

// DecisionRequest is the body of a rejection.
type DecisionRequest struct {
	Reason string `json:"reason"`
}

// SuspendRequest is the body of a suspension or reinstatement.
type SuspendRequest struct {
	Reason string `json:"reason"`
	Source string `json:"source"`
}

// ChangePlacementRequest is the body of PUT /staff/instructors/:id/placement. A nil BranchText keeps
// the branch (cleared when the school changes); "" clears it.
type ChangePlacementRequest struct {
	Reason     string          `json:"reason"`
	SchoolID   *uint           `json:"school_id"`
	NewSchool  *NewSchoolInput `json:"new_school"`
	BranchText *string         `json:"branch_text"`
}

// ChangeOwnSchoolRequest is the body of PUT /instructors/me/school.
type ChangeOwnSchoolRequest struct {
	SchoolID   *uint           `json:"school_id"`
	NewSchool  *NewSchoolInput `json:"new_school"`
	BranchText *string         `json:"branch_text"`
}

// SetOwnBranchRequest is the body of PUT /instructors/me/branch (null or blank clears).
type SetOwnBranchRequest struct {
	BranchText *string `json:"branch_text"`
}

// CreateStaffUserRequest is the body of POST /staff/users.
type CreateStaffUserRequest struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

// StaffUserResult answers POST /staff/users (201).
type StaffUserResult struct {
	UsrID uint   `json:"usr_id"`
	Role  string `json:"role"`
}

// FileLink is a signed download link (5 minutes); the storage key is never returned.
type FileLink struct {
	URL              string `json:"url"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
}

// ApplicationInput holds the validated, normalised values of a sign-up: the national ID and licence
// number without spaces in upper case, the email in lower case and the phone as +E.164.
type ApplicationInput struct {
	FirstName     string
	LastName      string
	Email         string
	Phone         string
	IDType        string
	NationalID    string
	LicenceNumber string
	BranchText    string
	SchoolID      uint
	NewSchool     *NewSchoolInput
}
