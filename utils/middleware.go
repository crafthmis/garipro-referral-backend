package utils

import (
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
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

// CodeAccountDisabled is the error word of a disabled account (401).
const CodeAccountDisabled = "account_disabled"

// JWTWithRBACMiddleware validates the Bearer token, then reads the user's enabled flag and role from
// the database on every request (the token's role is ignored). It sets "user_id" (uint) and "role"
// (string, from the database) in the Gin context. A disabled user gets 401 account_disabled, a
// missing user 401.
func JWTWithRBACMiddleware() gin.HandlerFunc {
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
		state, err := services.GetUserSessionState(c, claims.UserID)
		if err != nil {
			log.Printf("[auth] session state lookup failed: %v", err)
			abort(c, http.StatusInternalServerError, "Could not verify the account")
			return
		}
		if state == nil {
			abort(c, http.StatusUnauthorized, "User no longer exists")
			return
		}
		if !state.Enabled {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   CodeAccountDisabled,
				Message: "Your account has been disabled. Contact GariPro support.",
			})
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("role", state.Role)
		c.Next()
	}
}

// RequirePermission lets the request through only when the user set by JWTWithRBACMiddleware holds
// "resource.action". No user is 401; a denied permission is 403 with required_permission.
func RequirePermission(resource, action string) gin.HandlerFunc {
	permission := resource + "." + action
	return func(c *gin.Context) {
		userID := c.GetUint("user_id")
		if userID == 0 {
			abort(c, http.StatusUnauthorized, "Authentication required")
			return
		}
		if !services.CheckUserAction(c, userID, permission) {
			c.AbortWithStatusJSON(http.StatusForbidden, models.PermissionDenied{
				APIResponse: models.APIResponse{
					Success: false,
					Error:   "Insufficient permissions",
					Data:    map[string]any{"required_permission": permission},
				},
				RequiredPermission: permission,
			})
			return
		}
		c.Next()
	}
}
