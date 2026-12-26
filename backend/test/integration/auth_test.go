package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	authHandler "vibe-ddd-golang/internal/application/auth/handler"
	authRepo "vibe-ddd-golang/internal/application/auth/repository"
	authService "vibe-ddd-golang/internal/application/auth/service"
	userHandler "vibe-ddd-golang/internal/application/user/handler"
	userRepo "vibe-ddd-golang/internal/application/user/repository"
	userService "vibe-ddd-golang/internal/application/user/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	types "vibe-ddd-golang/internal/common/type"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const itPhone = "+6281234567890"

type capturingSender struct {
	mu      sync.Mutex
	message string
}

func (s *capturingSender) Send(_ context.Context, _, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.message = message
	return nil
}

func (s *capturingSender) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.message
}

func integrationAuthConfig() *config.Config {
	cfg := &config.Config{}
	cfg.App.Environment = enum.DEVELOPMENT
	cfg.Auth = config.AuthConfig{
		JWTSecret:         "integration-secret-enough-length",
		JWTIssuer:         "wifi-store-test",
		AccessTTL:         15 * time.Minute,
		RefreshTTL:        720 * time.Hour,
		OTPLength:         6,
		OTPTTL:            5 * time.Minute,
		OTPMaxAttempts:    5,
		OTPResendCooldown: time.Minute,
		LoginMaxAttempts:  5,
		LoginLockDuration: 15 * time.Minute,
		SMSProvider:       "log",
		ExposeDevOTP:      true,
	}
	return cfg
}

// authStack is the real auth wiring lifecycle tests mount more domain handlers on:
// the same database, access-token manager, and protected group the API composes.
type authStack struct {
	router    *gin.Engine
	sender    *capturingSender
	tokens    *jwt.Manager
	protected *gin.RouterGroup
	db        *database.Database
}

// setupAuthStack wires real repositories, the auth service, and the access-token
// middleware over in-memory SQLite. The user handler is mounted on the same
// protected group so lifecycle tests (delete) exercise the real routes.
func setupAuthStack(t *testing.T, tune ...func(*config.Config)) authStack {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	log := testutil.NewSilentLogger()
	users := userRepo.NewUserRepository(params.Params{MainDB: db}, log)
	repo := authRepo.NewAuthRepository(params.Params{MainDB: db}, log)

	cfg := integrationAuthConfig()
	for _, apply := range tune {
		apply(cfg)
	}

	sender := &capturingSender{}
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, repo, sender, tokens, cfg, db, log)
	h := authHandler.NewAuthHandler(svc, log)

	r := testutil.NewTestRouter()
	api := r.Group("/api/v1")
	protected := api.Group("", middleware.Auth(tokens))
	h.RegisterRoutes(api, protected)
	userHandler.NewUserHandler(userService.NewUserService(users, log), log).RegisterRoutes(protected)
	return authStack{router: r, sender: sender, tokens: tokens, protected: protected, db: db}
}

func setupAuthIntegration(t *testing.T, tune ...func(*config.Config)) (*gin.Engine, *capturingSender) {
	t.Helper()
	stack := setupAuthStack(t, tune...)
	return stack.router, stack.sender
}

func call(t *testing.T, r *gin.Engine, method, path, body, token string) (*httptest.ResponseRecorder, types.ResponseAPI) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var env types.ResponseAPI
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return w, env
}

// register posts a registration body and requires the accepted envelope.
func register(t *testing.T, r *gin.Engine, body string) types.ResponseAPI {
	t.Helper()
	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register", body, "")
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	return env
}

// verifyRegistration submits the last delivered code for the phone.
func verifyRegistration(
	t *testing.T, r *gin.Engine, sender *capturingSender, phone string,
) types.ResponseAPI {
	t.Helper()
	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"`+phone+`","otp":"`+extractCode(t, sender.last())+`"}`, "")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	return env
}

func registerAndVerify(t *testing.T, r *gin.Engine, sender *capturingSender) map[string]any {
	t.Helper()

	env := register(t, r, `{"name":"John","phone":"081234567890","password":"password123"}`)
	require.Equal(t, itPhone, env.Data.(map[string]any)["phone"])

	return verifyRegistration(t, r, sender, "081234567890").Data.(map[string]any)
}

func extractCode(t *testing.T, message string) string {
	t.Helper()
	run := 0
	start := -1
	for i := 0; i < len(message); i++ {
		if message[i] >= '0' && message[i] <= '9' {
			if run == 0 {
				start = i
			}
			run++
			if run == 6 {
				return message[start : start+6]
			}
			continue
		}
		run = 0
	}
	t.Fatalf("no otp code found in message %q", message)
	return ""
}

func TestAuthIntegration_RegisterVerifyLoginMe(t *testing.T) {
	r, sender := setupAuthIntegration(t)
	payload := registerAndVerify(t, r, sender)

	token := payload["token"].(map[string]any)
	access := token["access_token"].(string)
	require.NotEmpty(t, access)

	w, env := call(t, r, http.MethodGet, "/api/v1/auth/me", "", access)
	require.Equal(t, http.StatusOK, w.Code)
	me := env.Data.(map[string]any)
	assert.Equal(t, itPhone, me["phone"])
	assert.Equal(t, "active", me["status"])

	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"password123"}`, "")
	require.Equal(t, http.StatusOK, w.Code)

	w, env = call(t, r, http.MethodGet, "/api/v1/auth/me", "", "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED", string(env.Code))
}

func TestAuthIntegration_DuplicateRegistrationConflicts(t *testing.T) {
	r, sender := setupAuthIntegration(t)
	registerAndVerify(t, r, sender)

	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"John","phone":"081234567890","password":"password123"}`, "")
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "PHONE_ALREADY_REGISTERED", string(env.Code))
}

func TestAuthIntegration_WrongCodeIsUnprocessable(t *testing.T) {
	r, _ := setupAuthIntegration(t)

	w, _ := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"John","phone":"081234567890","password":"password123"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code)

	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"081234567890","otp":"000000"}`, "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "UNPROCESSABLE_ENTITY", string(env.Code))
}

func TestAuthIntegration_ResendWithinCooldownIsRateLimited(t *testing.T) {
	r, _ := setupAuthIntegration(t)

	w, _ := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"John","phone":"081234567890","password":"password123"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code)

	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register/resend-otp",
		`{"phone":"081234567890"}`, "")
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "RATE_LIMITED", string(env.Code))
}

func TestAuthIntegration_RefreshRotationAndLogout(t *testing.T) {
	r, sender := setupAuthIntegration(t)
	payload := registerAndVerify(t, r, sender)

	first := payload["token"].(map[string]any)
	refresh := first["refresh_token"].(string)
	access := first["access_token"].(string)

	w, env := call(t, r, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+refresh+`"}`, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	rotated := env.Data.(map[string]any)["token"].(map[string]any)
	require.NotEqual(t, refresh, rotated["refresh_token"])

	// The rotated-away token is dead.
	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+refresh+`"}`, "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	// Logout revokes the current session; refreshing it fails afterwards.
	next := rotated["refresh_token"].(string)
	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/logout",
		`{"refresh_token":"`+next+`"}`, access)
	require.Equal(t, http.StatusOK, w.Code)

	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/refresh",
		`{"refresh_token":"`+next+`"}`, "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestAuthIntegration_LoginLockout(t *testing.T) {
	r, sender := setupAuthIntegration(t)
	registerAndVerify(t, r, sender)

	for i := 0; i < 5; i++ {
		w, _ := call(t, r, http.MethodPost, "/api/v1/auth/login",
			`{"phone":"081234567890","password":"wrong-password"}`, "")
		require.LessOrEqual(t, w.Code, http.StatusTooManyRequests)
	}

	w, env := call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"password123"}`, "")
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "RATE_LIMITED", string(env.Code))
}

// A pending account may re-submit its own email (review C1 / AC-AUTH-004).
func TestAuthIntegration_PendingAccountResubmitsOwnEmail(t *testing.T) {
	r, sender := setupAuthIntegration(t, func(cfg *config.Config) {
		cfg.Auth.OTPResendCooldown = 0 // the cooldown rule has its own test
	})

	w, _ := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti","phone":"081234567890","password":"password123","email":"Siti@Example.com"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())

	// Same phone, same email (different casing), corrected name and password.
	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti Rahma","phone":"0812-3456-7890","password":"password456","email":"siti@example.com"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	assert.Equal(t, "ACCEPTED", string(env.Code))

	// The replacement really landed: verify with the new code, then read the profile.
	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"081234567890","otp":"`+extractCode(t, sender.last())+`"}`, "")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	access := env.Data.(map[string]any)["token"].(map[string]any)["access_token"].(string)
	w, env = call(t, r, http.MethodGet, "/api/v1/auth/me", "", access)
	require.Equal(t, http.StatusOK, w.Code)
	me := env.Data.(map[string]any)
	assert.Equal(t, "Siti Rahma", me["name"])
	assert.Equal(t, "siti@example.com", me["email"])

	// The replaced password is the one that works.
	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"password456"}`, "")
	assert.Equal(t, http.StatusOK, w.Code)
}

// An email owned by a different account is still a conflict (review C1).
func TestAuthIntegration_RegistrationRejectsForeignEmail(t *testing.T) {
	r, _ := setupAuthIntegration(t)

	w, _ := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti","phone":"081234567890","password":"password123","email":"shared@example.com"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())

	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Budi","phone":"081211112222","password":"password123","email":"shared@example.com"}`, "")
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Equal(t, "EMAIL_ALREADY_REGISTERED", string(env.Code))
}

// A cooldown rejection must not touch the pending account: original name, email and
// password all survive, and no replacement code is issued (review C3 / API-AUTH-001).
func TestAuthIntegration_CooldownRejectionLeavesPendingProfileUntouched(t *testing.T) {
	r, sender := setupAuthIntegration(t)

	w, _ := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti","phone":"081234567890","password":"password123","email":"siti@example.com"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	firstCode := extractCode(t, sender.last())

	// Immediately re-submit with a different name, email and password.
	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Pengganti","phone":"081234567890","password":"hijacked123","email":"evil@example.com"}`, "")
	require.Equal(t, http.StatusTooManyRequests, w.Code, w.Body.String())
	assert.Equal(t, "RATE_LIMITED", string(env.Code))

	meta, ok := env.Data.(map[string]any)
	require.True(t, ok, "the 429 must expose retry_after_seconds")
	assert.Contains(t, meta, "retry_after_seconds")

	// No new code was issued, so the original one still verifies.
	assert.Equal(t, firstCode, extractCode(t, sender.last()))

	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"081234567890","otp":"`+firstCode+`"}`, "")
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	access := env.Data.(map[string]any)["token"].(map[string]any)["access_token"].(string)

	w, env = call(t, r, http.MethodGet, "/api/v1/auth/me", "", access)
	require.Equal(t, http.StatusOK, w.Code)
	me := env.Data.(map[string]any)
	assert.Equal(t, "Siti", me["name"], "the rejected request must not rename the account")
	assert.Equal(t, "siti@example.com", me["email"], "the rejected request must not replace the email")

	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"password123"}`, "")
	assert.Equal(t, http.StatusOK, w.Code, "the original password must still work")

	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"081234567890","password":"hijacked123"}`, "")
	assert.Equal(t, http.StatusUnauthorized, w.Code, "the rejected password must not be stored")
}

// The failure causes that used to share a code are distinguishable by code alone,
// without reading `message` (GitHub issue #1).
func TestAuthIntegration_FailureCodesAreDisambiguated(t *testing.T) {
	r, sender := setupAuthIntegration(t)

	// 400: an unsupported phone number (passes the length rule, fails normalization)
	// versus a body that fails validation.
	w, env := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti","phone":"0712345678","password":"password123"}`, "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PHONE_NUMBER", string(env.Code))

	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"S","phone":"081234567890","password":"short"}`, "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_PAYLOAD", string(env.Code))

	// Activate an account that owns both a phone and an email.
	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti","phone":"081234567890","password":"password123","email":"siti@example.com"}`, "")
	require.Equal(t, http.StatusAccepted, w.Code)
	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/register/verify",
		`{"phone":"081234567890","otp":"`+extractCode(t, sender.last())+`"}`, "")
	require.Equal(t, http.StatusCreated, w.Code)

	// 409: the phone owns an account ...
	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Siti","phone":"081234567890","password":"password123"}`, "")
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "PHONE_ALREADY_REGISTERED", string(env.Code))

	// ... versus the email being owned by another (fresh phone) account.
	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Budi","phone":"081211112222","password":"password123","email":"Siti@Example.com"}`, "")
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "EMAIL_ALREADY_REGISTERED", string(env.Code))
}

// Deleting an account releases its phone for registration again while the deleted
// row keeps its history and its email stays reserved (partial phone index,
// unconditional email index).
func TestAuthIntegration_DeletedAccountFreesPhoneButKeepsEmail(t *testing.T) {
	r, sender := setupAuthIntegration(t)

	const phone = "081234567890"
	register(t, r, `{"name":"John","phone":"`+phone+`","password":"password123","email":"john@example.com"}`)
	env := verifyRegistration(t, r, sender, phone)
	access := env.Data.(map[string]any)["token"].(map[string]any)["access_token"].(string)

	w, env := call(t, r, http.MethodGet, "/api/v1/auth/me", "", access)
	require.Equal(t, http.StatusOK, w.Code)
	id := uint(env.Data.(map[string]any)["id"].(float64))

	// Re-registering while the account is live still conflicts on the phone.
	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"John","phone":"`+phone+`","password":"password123"}`, "")
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "PHONE_ALREADY_REGISTERED", string(env.Code))

	w, _ = call(t, r, http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", id), "", access)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// The deleted account no longer authenticates and /auth/me rejects its token.
	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"`+phone+`","password":"password123"}`, "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	w, _ = call(t, r, http.MethodGet, "/api/v1/auth/me", "", access)
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	// The email stays reserved by the deleted row, with its own code rather than
	// the phone conflict code.
	w, env = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"John Again","phone":"`+phone+`","password":"newpassword123","email":"john@example.com"}`, "")
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Equal(t, "EMAIL_ALREADY_REGISTERED", string(env.Code))

	// A fresh email lets the released phone register and activate again.
	register(t, r, `{"name":"John Again","phone":"`+phone+`","password":"newpassword123","email":"john.again@example.com"}`)
	env = verifyRegistration(t, r, sender, phone)
	newID := uint(env.Data.(map[string]any)["user"].(map[string]any)["id"].(float64))
	assert.NotEqual(t, id, newID, "a fresh account row takes over the number")

	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"`+phone+`","password":"password123"}`, "")
	assert.Equal(t, http.StatusUnauthorized, w.Code, "the deleted account's password is gone")

	w, _ = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"phone":"`+phone+`","password":"newpassword123"}`, "")
	assert.Equal(t, http.StatusOK, w.Code)
}
