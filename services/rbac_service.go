package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"

	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// Swappable in tests (the middleware tests answer without a database).
var (
	GetUserSessionStateFn = getUserSessionState
	GetUserPermissionsFn  = getUserPermissions
	CheckUserActionFn     = checkUserAction
)

// GetUserSessionState returns the live state of a user (enabled flag and role, read from the
// database), or nil when the user does not exist. ctx is the *gin.Context.
func GetUserSessionState(ctx context.Context, userID uint) (*models.UserSessionState, error) {
	return GetUserSessionStateFn(ctx, userID)
}

// GetUserPermissions returns the permission names the user holds through their roles.
func GetUserPermissions(ctx context.Context, userID uint) ([]string, error) {
	return GetUserPermissionsFn(ctx, userID)
}

// CheckUserAction reports whether the user holds the permission ("resource.action"). It fails
// closed: a database error is logged and answers false.
func CheckUserAction(ctx context.Context, userID uint, permission string) bool {
	return CheckUserActionFn(ctx, userID, permission)
}

func getUserSessionState(ctx context.Context, userID uint) (*models.UserSessionState, error) {
	// The function answers NULL for a missing user, which the JSON return type cannot scan into a
	// string, so the scalar is read as a nullable string and decoded here.
	var raw sql.NullString
	params := []db.OrderedParam{{Name: "p_user_id", Value: userID}}
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_user_session_state", params, &raw,
		db.ResponseOption{ReturnType: db.ReturnTypeScalar}); err != nil {
		return nil, fmt.Errorf("failed to read the user session state: %w", err)
	}
	if !raw.Valid || raw.String == "" || raw.String == "null" {
		return nil, nil
	}
	var state models.UserSessionState
	if err := json.Unmarshal([]byte(raw.String), &state); err != nil {
		return nil, fmt.Errorf("failed to decode the user session state: %w", err)
	}
	if state.UserID == 0 {
		return nil, nil
	}
	return &state, nil
}

func getUserPermissions(ctx context.Context, userID uint) ([]string, error) {
	var names []string
	params := []db.OrderedParam{{Name: "p_user_id", Value: userID}}
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_get_user_permissions", params, &names,
		db.ResponseOption{ReturnType: db.ReturnTypeJSON}); err != nil {
		return nil, fmt.Errorf("failed to read the user permissions: %w", err)
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}

func checkUserAction(ctx context.Context, userID uint, permission string) bool {
	var allowed bool
	params := []db.OrderedParam{{Name: "p_user_id", Value: userID}, {Name: "p_permission_name", Value: permission}}
	if err := db.CallFunctionWithOptions(ctx, "public.fnc_check_user_action", params, &allowed,
		db.ResponseOption{ReturnType: db.ReturnTypeScalar}); err != nil {
		log.Printf("[rbac] permission check failed (denied): %v", err)
		return false
	}
	return allowed
}
