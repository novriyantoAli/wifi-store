package dto

import "time"

// RegisterRequest starts registration. Email is optional profile data; phone is
// the identity and is normalised to E.164 before storage.
type RegisterRequest struct {
	Name     string `json:"name" validate:"required,min=2,max=150"`
	Phone    string `json:"phone" validate:"required,min=9,max=20"`
	Password string `json:"password" validate:"required,min=8,max=72"`
	Email    string `json:"email" validate:"omitempty,email,max=255"`
}

// RegisterResponse acknowledges that a challenge was created. DevOTP is populated
// only in development so the flow can be exercised without an SMS provider.
type RegisterResponse struct {
	Phone        string `json:"phone"`
	OTPExpiresIn int64  `json:"otp_expires_in"`
	DevOTP       string `json:"dev_otp,omitempty"`
}

// VerifyRegistrationRequest completes registration with the delivered code.
type VerifyRegistrationRequest struct {
	Phone string `json:"phone" validate:"required,min=9,max=20"`
	OTP   string `json:"otp" validate:"required,min=4,max=8,numeric"`
}

// ResendOTPRequest re-issues a registration challenge, subject to the cooldown.
type ResendOTPRequest struct {
	Phone string `json:"phone" validate:"required,min=9,max=20"`
}

// LoginRequest authenticates an active account with phone and password.
type LoginRequest struct {
	Phone    string `json:"phone" validate:"required,min=9,max=20"`
	Password string `json:"password" validate:"required"`
}

// RefreshRequest rotates a refresh token for a new token pair.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// LogoutRequest revokes one refresh token. An empty token revokes every session
// belonging to the authenticated user.
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// TokenResponse is the token bundle returned by verify, login, and refresh.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"` // access-token lifetime in seconds
}

// UserResponse is the safe projection of an account (never includes credentials).
type UserResponse struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	Email     *string   `json:"email"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AuthResponse pairs the authenticated account with a fresh token pair.
type AuthResponse struct {
	User  UserResponse  `json:"user"`
	Token TokenResponse `json:"token"`
}
