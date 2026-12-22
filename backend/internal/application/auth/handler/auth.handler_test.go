package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/auth/dto"
	"vibe-ddd-golang/internal/application/auth/handler"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/pkg/reqctx"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func setupAuth(svc *testutil.MockAuthService, authenticated bool) *gin.Engine {
	r := testutil.NewTestRouter()
	h := handler.NewAuthHandler(svc, testutil.NewSilentLogger())

	api := r.Group("/api/v1")
	protected := api.Group("")
	if authenticated {
		protected.Use(func(c *gin.Context) {
			reqctx.SetPrincipal(c, reqctx.Principal{UserID: 1, Role: "customer"})
			c.Next()
		})
	}
	h.RegisterRoutes(api, protected)
	return r
}

func doAuth(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeAuth(t *testing.T, w *httptest.ResponseRecorder) types.ResponseAPI {
	t.Helper()
	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env
}

func TestRegister_Accepted(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("Register", mock.Anything, mock.AnythingOfType("*dto.RegisterRequest")).
		Return(&dto.RegisterResponse{Phone: "+6281234567890", OTPExpiresIn: 300, DevOTP: "123456"}, nil).Once()

	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/register",
		`{"name":"John","phone":"081234567890","password":"password123"}`)

	assert.Equal(t, http.StatusAccepted, w.Code)
	env := decodeAuth(t, w)
	assert.Equal(t, "ACCEPTED", string(env.Code))
	assert.NotEmpty(t, env.RequestID)
	svc.AssertExpectations(t)
}

func TestRegister_InvalidPayload(t *testing.T) {
	svc := new(testutil.MockAuthService) // service never called
	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/register",
		`{"name":"J","phone":"081234567890","password":"short"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(decodeAuth(t, w).Code))
	svc.AssertNotCalled(t, "Register", mock.Anything, mock.Anything)
}

func TestRegister_Conflict(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("Register", mock.Anything, mock.Anything).
		Return(nil, response.NewConflictException("phone number is already registered")).Once()

	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/register",
		`{"name":"John","phone":"081234567890","password":"password123"}`)

	assert.Equal(t, http.StatusConflict, w.Code)
	env := decodeAuth(t, w)
	assert.Equal(t, "CONFLICT", string(env.Code))
	assert.Equal(t, "phone number is already registered", env.Message)
}

func TestVerifyRegistration_Created(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("VerifyRegistration", mock.Anything, mock.AnythingOfType("*dto.VerifyRegistrationRequest")).
		Return(&dto.AuthResponse{
			User:  dto.UserResponse{ID: 1, Phone: "+6281234567890", Status: "active"},
			Token: dto.TokenResponse{AccessToken: "access", RefreshToken: "refresh", TokenType: "Bearer", ExpiresIn: 900},
		}, nil).Once()

	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"081234567890","otp":"123456"}`)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "CREATED", string(decodeAuth(t, w).Code))
}

func TestVerifyRegistration_InvalidCode(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("VerifyRegistration", mock.Anything, mock.Anything).
		Return(nil, response.NewUnprocessableException("invalid or expired verification code")).Once()

	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"081234567890","otp":"999999"}`)

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "UNPROCESSABLE_ENTITY", string(decodeAuth(t, w).Code))
}

func TestLogin_OK(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("Login", mock.Anything, mock.AnythingOfType("*dto.LoginRequest")).
		Return(&dto.AuthResponse{
			User:  dto.UserResponse{ID: 1, Phone: "+6281234567890", Status: "active"},
			Token: dto.TokenResponse{AccessToken: "access", RefreshToken: "refresh", TokenType: "Bearer", ExpiresIn: 900},
		}, nil).Once()

	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"password123"}`)

	assert.Equal(t, http.StatusOK, w.Code)
	env := decodeAuth(t, w)
	assert.Equal(t, "OK", string(env.Code))

	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	token, ok := data["token"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "access", token["access_token"])
}

func TestLogin_Locked(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("Login", mock.Anything, mock.Anything).
		Return(nil, response.NewRateLimitedException("too many failed attempts, try again later")).Once()

	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"assword123"}`)

	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "RATE_LIMITED", string(decodeAuth(t, w).Code))
}

func TestLogout_RequiresPrincipal(t *testing.T) {
	svc := new(testutil.MockAuthService)
	w := doAuth(setupAuth(svc, false), http.MethodPost, "/api/v1/auth/logout", `{}`)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(decodeAuth(t, w).Code))
	svc.AssertNotCalled(t, "Logout", mock.Anything, mock.Anything, mock.Anything)
}

func TestLogout_OK(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("Logout", mock.Anything, uint(1), mock.AnythingOfType("*dto.LogoutRequest")).Return(nil).Once()

	w := doAuth(setupAuth(svc, true), http.MethodPost, "/api/v1/auth/logout", `{"refresh_token":"abc"}`)

	assert.Equal(t, http.StatusOK, w.Code)
	svc.AssertExpectations(t)
}

func TestMe_RequiresPrincipal(t *testing.T) {
	svc := new(testutil.MockAuthService)
	w := doAuth(setupAuth(svc, false), http.MethodGet, "/api/v1/auth/me", "")

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	svc.AssertNotCalled(t, "Me", mock.Anything, mock.Anything)
}

func TestMe_OK(t *testing.T) {
	svc := new(testutil.MockAuthService)
	svc.On("Me", mock.Anything, uint(1)).
		Return(&dto.UserResponse{ID: 1, Phone: "+6281234567890", Role: "customer", Status: "active"}, nil).Once()

	w := doAuth(setupAuth(svc, true), http.MethodGet, "/api/v1/auth/me", "")

	assert.Equal(t, http.StatusOK, w.Code)
	env := decodeAuth(t, w)
	data, ok := env.Data.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "+6281234567890", data["phone"])
}
