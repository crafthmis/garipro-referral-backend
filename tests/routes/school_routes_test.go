package routes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/routes"
	"referral.garipro.com/services"
	"referral.garipro.com/utils"
)

// denyAll swaps the database lookups: every user exists, is enabled, and holds nothing, so each
// guarded route answers 403 naming the permission it needs.
func denyAll(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	oldS, oldC := services.GetUserSessionStateFn, services.CheckUserActionFn
	t.Cleanup(func() { services.GetUserSessionStateFn, services.CheckUserActionFn = oldS, oldC })
	services.GetUserSessionStateFn = func(_ context.Context, id uint) (*models.UserSessionState, error) {
		return &models.UserSessionState{UserID: id, Enabled: true, Role: "content_creator"}, nil
	}
	services.CheckUserActionFn = func(context.Context, uint, string) bool { return false }
}

func required(t *testing.T, r *gin.Engine, method, path, token string) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r.ServeHTTP(w, req)
	var body map[string]any
	json.Unmarshal(w.Body.Bytes(), &body)
	perm, _ := body["required_permission"].(string)
	return w.Code, perm
}

func TestSchoolRoutesRegisteredAndGuarded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterSchoolRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		registered[ri.Method+" "+ri.Path] = true
	}
	for _, want := range []string{
		"GET /api/schools/search", "GET /api/schools/:id", "GET /api/schools/:id/branches", "POST /api/schools",
		"GET /api/admin/schools", "POST /api/admin/schools/:id/verify", "POST /api/admin/schools/:id/merge",
	} {
		if !registered[want] {
			t.Errorf("route missing: %s", want)
		}
	}
	for _, gone := range []string{"POST /api/schools/:id/branches", "GET /api/admin/school-branches", "POST /api/admin/school-branches/:id/verify"} {
		if registered[gone] {
			t.Errorf("branch route still registered: %s", gone)
		}
	}

	tok, _ := utils.GenerateToken(5, "instructor")
	for _, c := range []struct{ method, path, perm string }{
		{"POST", "/api/schools", "schools.create"},
		{"GET", "/api/admin/schools", "schools.verify"},
		{"POST", "/api/admin/schools/1/verify", "schools.verify"},
		{"POST", "/api/admin/schools/1/merge", "schools.merge"},
	} {
		if code, _ := required(t, r, c.method, c.path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", c.method, c.path, code)
		}
		if code, perm := required(t, r, c.method, c.path, tok); code != http.StatusForbidden || perm != c.perm {
			t.Errorf("%s %s: %d requires %q, want 403 %q", c.method, c.path, code, perm, c.perm)
		}
	}
}

func TestMpesaAdminRoutesNeedPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterMpesaRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	tok, _ := utils.GenerateToken(5, "admin")
	for _, c := range []struct{ method, path, perm string }{
		{"GET", "/api/payments/mpesa/", "payments.read_all"},
		{"GET", "/api/payments/mpesa/stuck", "payments.read_stuck"},
		{"POST", "/api/payments/mpesa/7/resolve", "payments.resolve"},
	} {
		if code, perm := required(t, r, c.method, c.path, tok); code != http.StatusForbidden || perm != c.perm {
			t.Errorf("%s %s: %d requires %q, want 403 %q", c.method, c.path, code, perm, c.perm)
		}
	}
}

func TestAuthPermissionsRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	oldP := services.GetUserPermissionsFn
	services.GetUserPermissionsFn = func(context.Context, uint) ([]string, error) { return []string{"schools.create"}, nil }
	t.Cleanup(func() { services.GetUserPermissionsFn = oldP })
	r := gin.New()
	routes.RegisterAuthRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	if code, _ := required(t, r, "GET", "/api/auth/permissions", ""); code != http.StatusUnauthorized {
		t.Errorf("without a token: %d", code)
	}
	tok, _ := utils.GenerateToken(5, "student")
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/auth/permissions", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w, req)
	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Role        string   `json:"role"`
			Permissions []string `json:"permissions"`
		} `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &body)
	// The role comes from the database (content_creator), not from the token (student).
	if w.Code != 200 || !body.Success || body.Data.Role != "content_creator" || len(body.Data.Permissions) != 1 {
		t.Errorf("permissions: %d %s", w.Code, w.Body.String())
	}
}
