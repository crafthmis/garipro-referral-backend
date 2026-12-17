package routes_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/routes"
	"referral.garipro.com/utils"
)

func TestInstructorRoutesRegisteredAndGuarded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	denyAll(t)
	r := gin.New()
	routes.RegisterInstructorRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())
	routes.RegisterSchoolRoutes(r.Group("/api"), utils.JWTWithRBACMiddleware())

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		registered[ri.Method+" "+ri.Path] = true
	}
	tok, _ := utils.GenerateToken(5, "student")
	for _, c := range []struct{ method, path, route, perm string }{
		{"GET", "/api/staff/applications", "", "applications.read"},
		{"GET", "/api/staff/applications/3", "/api/staff/applications/:id", "applications.read"},
		{"PUT", "/api/staff/applications/3", "/api/staff/applications/:id", "applications.edit"},
		{"POST", "/api/staff/applications/3/approve", "/api/staff/applications/:id/approve", "applications.approve"},
		{"POST", "/api/staff/applications/3/reject", "/api/staff/applications/:id/reject", "applications.reject"},
		{"GET", "/api/staff/applications/3/files/4/link", "/api/staff/applications/:id/files/:fileId/link", "applications.read_files"},
		{"POST", "/api/staff/instructors", "", "instructors.create"},
		{"GET", "/api/staff/instructors", "", "instructors.read"},
		{"GET", "/api/staff/instructors/3", "/api/staff/instructors/:id", "instructors.read"},
		{"POST", "/api/staff/instructors/3/suspend", "/api/staff/instructors/:id/suspend", "instructors.suspend"},
		{"POST", "/api/staff/instructors/3/reinstate", "/api/staff/instructors/:id/reinstate", "instructors.reinstate"},
		{"PUT", "/api/staff/instructors/3/placement", "/api/staff/instructors/:id/placement", "instructors.change_placement"},
		{"POST", "/api/staff/users", "", "staff_users.create"},
		{"GET", "/api/instructors/me", "", "instructors.read_own"},
		{"GET", "/api/instructors/me/applications/3/files/4/link", "/api/instructors/me/applications/:id/files/:fileId/link", "instructors.read_own"},
		{"PUT", "/api/instructors/me/school", "", "instructors.change_own_school"},
		{"PUT", "/api/instructors/me/branch", "", "instructors.change_own_branch"},
		{"PUT", "/api/admin/schools/3", "/api/admin/schools/:id", "schools.edit"},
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
	if !registered["POST /api/instructor-applications"] {
		t.Error("the public sign-up route is missing")
	}
}
