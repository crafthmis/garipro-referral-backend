package routes_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/routes"
	"referral.garipro.com/utils"
)

func TestReferralAndLOVRoutesRegisteredAndGuarded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterReferralRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	routes.RegisterLOVRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		registered[ri.Method+" "+ri.Path] = true
	}
	tok, _ := utils.GenerateToken(5, "student")
	for _, c := range []struct{ method, path, route, perm string }{
		{"POST", "/api/referrals", "", "referrals.create"},
		{"GET", "/api/instructors/me/referrals", "", "referrals.read_own"},
		{"GET", "/api/staff/referrals", "", "referrals.read_all"},
		{"POST", "/api/staff/referrals/3/revoke", "/api/staff/referrals/:id/revoke", "referrals.revoke"},
		{"GET", "/api/admin/lov/identification_documents", "/api/admin/lov/:type", "lov.manage"},
		{"POST", "/api/admin/lov/identification_documents", "/api/admin/lov/:type", "lov.manage"},
		{"PUT", "/api/admin/lov/identification_documents/3", "/api/admin/lov/:type/:lovId", "lov.manage"},
	} {
		route := c.route
		if route == "" {
			route = c.path
		}
		if !registered[c.method+" "+route] {
			t.Errorf("route missing: %s %s", c.method, route)
		}
		if code, _ := required(t, r, c.method, c.path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", c.method, c.path, code)
		}
		if code, perm := required(t, r, c.method, c.path, tok); code != http.StatusForbidden || perm != c.perm {
			t.Errorf("%s %s: %d requires %q, want 403 %q", c.method, c.path, code, perm, c.perm)
		}
	}
	// The link check and the public list read need no sign-in.
	for _, key := range []string{"POST /api/referrals/verify", "GET /api/lov/:type"} {
		if !registered[key] {
			t.Errorf("public route missing: %s", key)
		}
	}
}
