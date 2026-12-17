package models

// List-of-values type names (docs/instructor_api.md).
const (
	LOVTypeIdentificationDocuments = "identification_documents"
	LOVTypeApplicationDocuments    = "application_documents"

	// DefaultIDTypeCode is the ID type used when none is given (staff creation).
	DefaultIDTypeCode = "national_id"
)

// LOVValue is one value of a list of values. Metadata is type specific JSON (see IDTypeMetadata and
// DocumentTypeMetadata).
type LOVValue struct {
	LovID       uint           `json:"lov_id"`
	Type        string         `json:"type"`
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	Description *string        `json:"description"`
	Enabled     bool           `json:"enabled"`
	Metadata    map[string]any `json:"metadata"`
}

// CreateLOVRequest is the body of POST /admin/lov/:type. Enabled defaults to true.
type CreateLOVRequest struct {
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	Description *string        `json:"description"`
	Enabled     *bool          `json:"enabled"`
	Metadata    map[string]any `json:"metadata"`
}

// UpdateLOVRequest is the body of PUT /admin/lov/:type/:lovId (a nil field is kept; the code cannot change).
type UpdateLOVRequest struct {
	Name        *string        `json:"name"`
	Description *string        `json:"description"`
	Enabled     *bool          `json:"enabled"`
	Metadata    map[string]any `json:"metadata"`
}

// IDTypeMetadata is the metadata of an identification_documents value.
type IDTypeMetadata struct {
	Pattern string `json:"pattern"`
	Hint    string `json:"hint"`
}

// DocumentTypeMetadata is the metadata of an application_documents value.
type DocumentTypeMetadata struct {
	Mandatory bool     `json:"mandatory"`
	ImageOnly bool     `json:"image_only"`
	MaxBytes  int64    `json:"max_bytes"`
	Formats   []string `json:"formats"`
}

// DocumentType is an enabled application document with its parsed rules (read from the list, never
// hard coded).
type DocumentType struct {
	Code string
	Name string
	DocumentTypeMetadata
}
