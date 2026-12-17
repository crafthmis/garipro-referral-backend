package utils_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/utils"
)

func TestTokenAndMiddleware(t *testing.T) {
	t.Setenv("JWT_SECRET_KEY", "test-secret-test-secret-test-secret")
	gin.SetMode(gin.TestMode)
	tok, err := utils.GenerateToken(7, "admin")
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.GET("/a", utils.JWTMiddleware(), utils.RequireRole("admin"), func(c *gin.Context) {
		c.JSON(200, gin.H{"id": c.GetUint("user_id")})
	})
	r.GET("/s", utils.JWTMiddleware(), utils.RequireRole("student"), func(c *gin.Context) {})

	do := func(path, auth string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		r.ServeHTTP(w, req)
		return w.Code
	}
	if c := do("/a", "Bearer "+tok); c != 200 {
		t.Fatalf("valid token: %d", c)
	}
	if c := do("/a", ""); c != 401 {
		t.Fatalf("no header: %d", c)
	}
	if c := do("/a", "Bearer x.y.z"); c != 401 {
		t.Fatalf("bad token: %d", c)
	}
	if c := do("/s", "Bearer "+tok); c != 403 {
		t.Fatalf("wrong role: %d", c)
	}
}
