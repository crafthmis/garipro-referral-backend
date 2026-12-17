package services_test

import (
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/services"
	"referral.garipro.com/tests/testutil"
)

// The service functions go through the repo's db package against the dev database (read only). A
// user id that does not exist must come back as nil / empty / false, never as an error.
func TestRBACServiceUnknownUser(t *testing.T) {
	testutil.OpenDB(t) // skips with a message when the database is unreachable; also sets POSTGRES_*
	db.InitializeEncryption()
	ctx, _ := gin.CreateTestContext(nil)

	state, err := services.GetUserSessionState(ctx, 2147483000)
	if err != nil || state != nil {
		t.Errorf("unknown user session state: %+v, %v", state, err)
	}
	perms, err := services.GetUserPermissions(ctx, 2147483000)
	if err != nil || perms == nil || len(perms) != 0 {
		t.Errorf("unknown user permissions: %v, %v", perms, err)
	}
	if services.CheckUserAction(ctx, 2147483000, "schools.create") {
		t.Error("unknown user allowed")
	}
}

// An existing user (any row of the dev database) decodes into the typed state.
func TestRBACServiceExistingUser(t *testing.T) {
	conn := testutil.OpenDB(t)
	var id uint
	var role string
	if err := conn.QueryRow(`SELECT usr_id, role FROM public.tbl_user ORDER BY usr_id LIMIT 1`).Scan(&id, &role); err != nil {
		testutil.Skip(t, "no user in the dev database: %v", err)
	}
	ctx, _ := gin.CreateTestContext(nil)
	state, err := services.GetUserSessionState(ctx, id)
	if err != nil || state == nil || state.UserID != id || state.Role != role {
		t.Fatalf("session state: %+v, %v", state, err)
	}
	if perms, err := services.GetUserPermissions(ctx, id); err != nil || perms == nil {
		t.Errorf("permissions: %v, %v", perms, err)
	}
}
