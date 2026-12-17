package models

// AuthTokenResponse is returned on a successful OTP verification.
type AuthTokenResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}
