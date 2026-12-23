package handler

import (
	"errors"
	"io"
	"net/http"

	"vibe-ddd-golang/internal/application/auth/dto"
	"vibe-ddd-golang/internal/application/auth/service"
	"vibe-ddd-golang/internal/common/enum"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqbind"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type AuthHandler struct {
	service service.AuthService
	logger  *zap.Logger
}

func NewAuthHandler(service service.AuthService, logger *zap.Logger) *AuthHandler {
	return &AuthHandler{service: service, logger: logger}
}

// Register godoc
// @Summary Start phone-number registration
// @Description Creates a pending account (or replaces the profile of a pending one) and sends a one-time code by SMS.
// @Description In development the generated code is echoed as `dev_otp`.
// @Tags auth
// @Accept json
// @Produce json
// @Param registration body dto.RegisterRequest true "Registration request"
// @Success 202 {object} types.ResponseAPI "Verification code sent"
// @Failure 400 {object} types.ResponseAPI "Invalid request body (INVALID_PAYLOAD) or unsupported phone number (INVALID_PHONE_NUMBER)"
// @Failure 409 {object} types.ResponseAPI "PHONE_ALREADY_REGISTERED or EMAIL_ALREADY_REGISTERED"
// @Failure 429 {object} types.ResponseAPI "Verification code requested too recently"
// @Failure 502 {object} types.ResponseAPI "SMS provider failed"
// @Router /auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Register(c.Request.Context(), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusAccepted,
		Code:       enum.CodeAccepted,
		Message:    "Verification code sent.",
		Data:       res,
	})
}

// VerifyRegistration godoc
// @Summary Verify the registration code
// @Description Activates the pending account and returns the first token pair.
// @Tags auth
// @Accept json
// @Produce json
// @Param verification body dto.VerifyRegistrationRequest true "Verification request"
// @Success 201 {object} types.ResponseAPI "Account activated"
// @Failure 400 {object} types.ResponseAPI "Invalid request body (INVALID_PAYLOAD) or unsupported phone number (INVALID_PHONE_NUMBER)"
// @Failure 409 {object} types.ResponseAPI "Phone number already verified (CONFLICT)"
// @Failure 422 {object} types.ResponseAPI "Invalid or expired verification code"
// @Failure 429 {object} types.ResponseAPI "Too many verification attempts"
// @Router /auth/register/verify [post]
func (h *AuthHandler) VerifyRegistration(c *gin.Context) {
	var req dto.VerifyRegistrationRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.VerifyRegistration(c.Request.Context(), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusCreated,
		Code:       enum.CodeCreated,
		Message:    "Account verified.",
		Data:       res,
	})
}

// ResendRegistrationOTP godoc
// @Summary Resend the registration code
// @Description Issues a new verification code, invalidating the previous one. Rate limited by the resend cooldown.
// @Tags auth
// @Accept json
// @Produce json
// @Param resend body dto.ResendOTPRequest true "Resend request"
// @Success 202 {object} types.ResponseAPI "Verification code sent"
// @Failure 400 {object} types.ResponseAPI "Invalid request body (INVALID_PAYLOAD) or unsupported phone number (INVALID_PHONE_NUMBER)"
// @Failure 404 {object} types.ResponseAPI "Registration not found"
// @Failure 409 {object} types.ResponseAPI "PHONE_ALREADY_REGISTERED"
// @Failure 429 {object} types.ResponseAPI "Requested too recently"
// @Router /auth/register/resend-otp [post]
func (h *AuthHandler) ResendRegistrationOTP(c *gin.Context) {
	var req dto.ResendOTPRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.ResendRegistrationOTP(c.Request.Context(), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusAccepted,
		Code:       enum.CodeAccepted,
		Message:    "Verification code sent.",
		Data:       res,
	})
}

// Login godoc
// @Summary Log in with phone number and password
// @Tags auth
// @Accept json
// @Produce json
// @Param credentials body dto.LoginRequest true "Login request"
// @Success 200 {object} types.ResponseAPI "Authenticated"
// @Failure 400 {object} types.ResponseAPI "Invalid request body"
// @Failure 401 {object} types.ResponseAPI "Invalid phone number or password"
// @Failure 403 {object} types.ResponseAPI "Phone number not verified or account suspended"
// @Failure 429 {object} types.ResponseAPI "Account temporarily locked"
// @Router /auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Login(c.Request.Context(), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Logged in.",
		Data:       res,
	})
}

// Refresh godoc
// @Summary Rotate a refresh token
// @Description Revokes the presented refresh token and returns a new token pair.
// @Tags auth
// @Accept json
// @Produce json
// @Param refresh body dto.RefreshRequest true "Refresh request"
// @Success 200 {object} types.ResponseAPI "New token pair"
// @Failure 400 {object} types.ResponseAPI "Invalid request body"
// @Failure 401 {object} types.ResponseAPI "Refresh token invalid, revoked, or expired"
// @Router /auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req dto.RefreshRequest
	if err := reqbind.Bind(c, &req); err != nil {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}
	if err := response.Validate(c, &req); err != nil {
		return
	}

	res, err := h.service.Refresh(c.Request.Context(), &req)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Token refreshed.",
		Data:       res,
	})
}

// Logout godoc
// @Summary Log out
// @Description Revokes the supplied refresh token, or every session of the caller when no token is supplied.
// @Tags auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param logout body dto.LogoutRequest false "Logout request"
// @Success 200 {object} types.ResponseAPI "Logged out"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Router /auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	principal, ok := reqctx.PrincipalFrom(c)
	if !ok {
		response.Render(c, response.NewUnauthorizedException("authentication required"))
		return
	}

	var req dto.LogoutRequest
	if err := reqbind.Bind(c, &req); err != nil && !errors.Is(err, io.EOF) {
		response.Render(c, response.NewBadRequestException("Invalid request body").WithCause(err))
		return
	}

	if err := h.service.Logout(c.Request.Context(), principal.UserID, &req); err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "Logged out.",
		Data:       nil,
	})
}

// Me godoc
// @Summary Get the authenticated account
// @Tags auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} types.ResponseAPI "Current account"
// @Failure 401 {object} types.ResponseAPI "Authentication required"
// @Router /auth/me [get]
func (h *AuthHandler) Me(c *gin.Context) {
	principal, ok := reqctx.PrincipalFrom(c)
	if !ok {
		response.Render(c, response.NewUnauthorizedException("authentication required"))
		return
	}

	user, err := h.service.Me(c.Request.Context(), principal.UserID)
	if err != nil {
		response.Render(c, err)
		return
	}

	response.Send(c, &types.Response{
		HTTPStatus: http.StatusOK,
		Code:       enum.CodeOK,
		Message:    "OK",
		Data:       user,
	})
}

// RegisterRoutes mounts the public credential endpoints on `public` and the
// authenticated session endpoints on `protected`.
func (h *AuthHandler) RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup) {
	auth := public.Group("/auth")
	{
		auth.POST("/register", h.Register)
		auth.POST("/register/verify", h.VerifyRegistration)
		auth.POST("/register/resend-otp", h.ResendRegistrationOTP)
		auth.POST("/login", h.Login)
		auth.POST("/refresh", h.Refresh)
	}

	secured := protected.Group("/auth")
	{
		secured.POST("/logout", h.Logout)
		secured.GET("/me", h.Me)
	}
}
