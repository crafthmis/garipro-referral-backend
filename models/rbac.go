package models

// UserSessionState is the live state of a user, read from the database on every request.
type UserSessionState struct {
	UserID  uint   `json:"usr_id"`
	Enabled bool   `json:"enabled"`
	Role    string `json:"role"`
}

// PermissionsResponse is the answer of GET /api/auth/permissions.
type PermissionsResponse struct {
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// PermissionDenied is the 403 answer of RequirePermission: the APIResponse envelope plus the
// permission that was missing, at the top level as the LMS does and in data.
type PermissionDenied struct {
	APIResponse
	RequiredPermission string `json:"required_permission"`
}
