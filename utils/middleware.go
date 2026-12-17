package utils

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
)

// JWTMiddleware validates the Bearer token and sets "user_id" (uint) and "role" (string) in the
// Gin context. No database is read.
func JWTMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			abort(c, http.StatusUnauthorized, "Authorization header required")
			return
		}
		token := strings.TrimPrefix(header, "Bearer ")
		if token == header || token == "" {
			abort(c, http.StatusUnauthorized, "Invalid authorization header format")
			return
		}
		claims, err := ValidateToken(token)
		if err != nil {
			abort(c, http.StatusUnauthorized, "Invalid or expired token")
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("role", claims.Role)
		c.Next()
	}
}

// RequireRole lets the request through only when the role set by JWTMiddleware is one of roles.
func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString("role")
		for _, r := range roles {
			if r == role {
				c.Next()
				return
			}
		}
		abort(c, http.StatusForbidden, "Insufficient role")
	}
}

func abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, models.APIResponse{Success: false, Error: msg})
}
