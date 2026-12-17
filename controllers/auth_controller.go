package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
	"referral.garipro.com/utils"
)

// respondAuthError answers a services.AuthError with its HTTP status and reports whether it did.
func respondAuthError(ctx *gin.Context, err error, fallbackStatus int, fallbackMsg string) {
	if ae, ok := services.AsAuthError(err); ok {
		status := http.StatusBadRequest
		switch ae.Code {
		case services.AuthCodeLocked, services.AuthCodeRateLimited:
			status = http.StatusTooManyRequests
			if ae.WaitSeconds > 0 {
				ctx.Header("Retry-After", itoa(ae.WaitSeconds))
			}
		case services.AuthCodeInvalidOTP, services.AuthCodeExpiredOTP:
			status = http.StatusUnauthorized
		case services.AuthCodeDeliveryFailed:
			status = http.StatusBadGateway
		}
		ctx.JSON(status, models.APIResponse{Success: false, Error: ae.Code, Message: ae.Message})
		return
	}
	ctx.JSON(fallbackStatus, models.APIResponse{Success: false, Error: fallbackMsg})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// SendOTP generates and dispatches a one-time code by email and SMS.
func SendOTP(ctx *gin.Context) {
	var req models.SendOTPRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	if err := services.SendOTP(ctx, req); err != nil {
		respondAuthError(ctx, err, http.StatusInternalServerError, "Failed to send OTP")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "If the account exists, a code has been sent"})
}

// VerifyOTP validates the code and returns a JWT on success.
func VerifyOTP(ctx *gin.Context) {
	var req models.VerifyOTPRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
		return
	}
	user, err := services.VerifyOTP(ctx, req)
	if err != nil {
		respondAuthError(ctx, err, http.StatusInternalServerError, "Failed to verify OTP")
		return
	}
	token, err := utils.GenerateToken(user.UserID, user.Role)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to issue token"})
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "OTP verified successfully",
		Data:    models.AuthTokenResponse{Token: token, User: *user},
	})
}

// GetMyPermissions answers the role and the permission names of the signed-in user. Both come from
// the database (JWTWithRBACMiddleware sets the role from it).
func GetMyPermissions(ctx *gin.Context) {
	permissions, err := services.GetUserPermissions(ctx, ctx.GetUint("user_id"))
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to load permissions", Message: err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    models.PermissionsResponse{Role: ctx.GetString("role"), Permissions: permissions},
	})
}
