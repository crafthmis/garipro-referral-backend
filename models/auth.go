package models

import "github.com/golang-jwt/jwt/v5"

// Roles of the referral system.
const (
	RoleStudent        = "student"
	RoleInstructor     = "instructor"
	RoleContentCreator = "content_creator"
	RoleAdmin          = "admin"
)

// Claims are the JWT claims. The role is the one held at login time.
type Claims struct {
	UserID uint   `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// SendOTPRequest asks for a code. Identifier is an email address or a phone number.
type SendOTPRequest struct {
	Identifier string `json:"identifier" binding:"required"`
}

// VerifyOTPRequest checks a code.
type VerifyOTPRequest struct {
	Identifier string `json:"identifier" binding:"required"`
	OTP        string `json:"otp" binding:"required"`
}

// User is the user as the API shows it.
type User struct {
	UserID      uint   `json:"user_id"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Role        string `json:"role"`
	Enabled     bool   `json:"enabled"`
	DateCreated string `json:"date_created"`
	LastUpdated string `json:"last_updated"`
}
