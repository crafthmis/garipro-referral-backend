package models

// School statuses.
const (
	SchoolStatusUnverified = "unverified"
	SchoolStatusVerified   = "verified"
	SchoolStatusMerged     = "merged"
)

// School is a registry school. BranchCount is set by the search and list reads only.
type School struct {
	SchoolID      uint    `json:"school_id"`
	Name          string  `json:"name"`
	Town          string  `json:"town"`
	County        string  `json:"county"`
	CountyName    *string `json:"county_name"`
	LicenceNumber *string `json:"licence_number"`
	Status        string  `json:"status"`
	MergedInto    *uint   `json:"merged_into"`
	BranchCount   *int    `json:"branch_count,omitempty"`
	CreatedBy     uint    `json:"created_by"`
	DateCreated   string  `json:"date_created"`
	LastUpdated   string  `json:"last_updated"`
}

// SchoolBranch is a branch of a registry school. SchoolName is set by the staff review list only.
type SchoolBranch struct {
	BranchID    uint   `json:"branch_id"`
	SchoolID    uint   `json:"school_id"`
	SchoolName  string `json:"school_name,omitempty"`
	Name        string `json:"name"`
	Town        string `json:"town"`
	County      string `json:"county"`
	Status      string `json:"status"`
	MergedInto  *uint  `json:"merged_into"`
	CreatedBy   uint   `json:"created_by"`
	DateCreated string `json:"date_created"`
	LastUpdated string `json:"last_updated"`
}

// SchoolDetail is one school with its live branches.
type SchoolDetail struct {
	School
	Branches []SchoolBranch `json:"branches"`
}

// SchoolSearchRequest is the query of GET /schools/search.
type SchoolSearchRequest struct {
	Q      string `form:"q"`
	County string `form:"county"`
	Limit  int    `form:"limit"`
}

// SchoolReviewRequest is the query of the staff lists.
type SchoolReviewRequest struct {
	Status string `form:"status"`
	Limit  int    `form:"limit"`
	Offset int    `form:"offset"`
}

// ProposeSchoolRequest adds a missing school.
type ProposeSchoolRequest struct {
	Name          string `json:"name"`
	Town          string `json:"town"`
	County        string `json:"county"`
	LicenceNumber string `json:"licence_number"`
}

// ProposeSchoolBranchRequest adds a missing branch to a school.
type ProposeSchoolBranchRequest struct {
	Name   string `json:"name"`
	Town   string `json:"town"`
	County string `json:"county"`
}

// MergeSchoolRequest folds the school in the path into IntoSchoolID.
type MergeSchoolRequest struct {
	IntoSchoolID uint `json:"into_school_id"`
}

// EditSchoolRequest is the body of PUT /admin/schools/:id; a nil field is kept, "" clears the licence number.
type EditSchoolRequest struct {
	Reason        string  `json:"reason"`
	Name          *string `json:"name"`
	Town          *string `json:"town"`
	County        *string `json:"county"`
	LicenceNumber *string `json:"licence_number"`
}

// SchoolProposer is the user who entered a school (read for the edit notice).
type SchoolProposer struct {
	UsrID     uint   `json:"usr_id"`
	Role      string `json:"role"`
	FirstName string `json:"first_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

// UserContact is where a user is told.
type UserContact struct {
	UsrID uint   `json:"usr_id"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

// SchoolProposeResult answers a propose: Existing is true when a matching school or branch was
// already in the registry (nothing was written).
type SchoolProposeResult struct {
	School   *School       `json:"school,omitempty"`
	Branch   *SchoolBranch `json:"branch,omitempty"`
	Existing bool          `json:"existing"`
}

// SchoolReviewList is the staff list of schools.
type SchoolReviewList struct {
	Items  []School `json:"items"`
	Total  int      `json:"total"`
	Limit  int      `json:"limit"`
	Offset int      `json:"offset"`
}

// SchoolBranchReviewList is the staff list of branches.
type SchoolBranchReviewList struct {
	Items  []SchoolBranch `json:"items"`
	Total  int            `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}
