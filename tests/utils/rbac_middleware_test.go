package utils_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/utils"
)

type fakeUser struct {
	enabled bool
	role    string
	perms   map[string]bool
}

// fakeRBAC swaps the database lookups for an in-memory user table.
func fakeRBAC(t *testing.T, users map[uint]fakeUser, lookupErr error) {
	t.Helper()
	oldS, oldC := services.GetUserSessionStateFn, services.CheckUserActionFn
	t.Cleanup(func() { services.GetUserSessionStateFn, services.CheckUserActionFn = oldS, oldC })
	services.GetUserSessionStateFn = func(_ context.Context, id uint) (*models.UserSessionState, error) {
		if lookupErr != nil {
			return nil, lookupErr
		}
		u, ok := users[id]
		if !ok {
			return nil, nil
		}
		return &models.UserSessionState{UserID: id, Enabled: u.enabled, Role: u.role}, nil
	}
	services.CheckUserActionFn = func(_ context.Context, id uint, p string) bool { return users[id].perms[p] }
}

func serve(r *gin.Engine, token string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r.ServeHTTP(w, req)
	return w
}

func TestJWTWithRBACMiddlewareAndRequirePermission(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	gin.SetMode(gin.TestMode)
	fakeRBAC(t, map[uint]fakeUser{
		1: {true, "content_creator", map[string]bool{"schools.create": true}},
		2: {false, "content_creator", map[string]bool{"schools.create": true}},
		3: {true, "admin", map[string]bool{"schools.create": true, "payments.read_all": true}},
	}, nil)

	var seenRole string
	r := gin.New()
	r.GET("/x", utils.JWTWithRBACMiddleware(), utils.RequirePermission("schools", "create"), func(c *gin.Context) {
		seenRole = c.GetString("role")
		c.JSON(200, models.APIResponse{Success: true})
	})
	r.GET("/pay", utils.JWTWithRBACMiddleware(), utils.RequirePermission("payments", "read_all"), func(c *gin.Context) {})

	// Allowed. The token claims admin but the database says content_creator: the database wins.
	adminTok, _ := utils.GenerateToken(1, "admin")
	if w := serve(r, adminTok); w.Code != 200 || seenRole != "content_creator" {
		t.Errorf("allowed: %d role %q", w.Code, seenRole)
	}
	// No token, bad token.
	if w := serve(r, ""); w.Code != 401 {
		t.Errorf("no token: %d", w.Code)
	}
	if w := serve(r, "garbage"); w.Code != 401 {
		t.Errorf("bad token: %d", w.Code)
	}
	// Disabled user.
	tok2, _ := utils.GenerateToken(2, "content_creator")
	w := serve(r, tok2)
	var body models.APIResponse
	json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 401 || body.Error != "account_disabled" || body.Message == "" {
		t.Errorf("disabled: %d %+v", w.Code, body)
	}
	// Missing user.
	tok9, _ := utils.GenerateToken(9, "admin")
	if w := serve(r, tok9); w.Code != 401 {
		t.Errorf("missing user: %d", w.Code)
	}
	// Denied permission: 403 with required_permission.
	tok1, _ := utils.GenerateToken(1, "content_creator")
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/pay", nil)
	req.Header.Set("Authorization", "Bearer "+tok1)
	r.ServeHTTP(w, req)
	var denied map[string]any
	json.Unmarshal(w.Body.Bytes(), &denied)
	if w.Code != 403 || denied["error"] != "Insufficient permissions" || denied["required_permission"] != "payments.read_all" {
		t.Errorf("denied: %d %v", w.Code, denied)
	}
}

func TestJWTWithRBACMiddlewareLookupFailureFailsClosed(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	gin.SetMode(gin.TestMode)
	fakeRBAC(t, nil, context.DeadlineExceeded)
	r := gin.New()
	r.GET("/x", utils.JWTWithRBACMiddleware(), func(c *gin.Context) { c.Status(200) })
	tok, _ := utils.GenerateToken(1, "admin")
	if w := serve(r, tok); w.Code == 200 {
		t.Errorf("a failed lookup let the request through: %d", w.Code)
	}
}

func TestRequirePermissionWithoutUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", utils.RequirePermission("schools", "create"), func(c *gin.Context) { c.Status(200) })
	if w := serve(r, ""); w.Code != 401 {
		t.Errorf("no user: %d", w.Code)
	}
}
