package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/auth/dto"
	authEntity "vibe-ddd-golang/internal/application/auth/entity"
	"vibe-ddd-golang/internal/application/auth/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const canonicalPhone = "+6281234567890"

type fakeSender struct {
	mu      sync.Mutex
	calls   int
	to      string
	message string
	err     error
}

func (f *fakeSender) Send(_ context.Context, to, message string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.to = to
	f.message = message
	return f.err
}

func (f *fakeSender) lastMessage() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.message
}

func testConfig() *config.Config {
	cfg := &config.Config{}
	cfg.App.Environment = enum.DEVELOPMENT
	cfg.Auth = config.AuthConfig{
		JWTSecret:         "test-secret-with-enough-length",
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

func newAuthService(
	users *testutil.MockUserRepository, repo *testutil.MockAuthRepository, sender *fakeSender,
) service.AuthService {
	cfg := testConfig()
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	return service.NewAuthService(users, repo, sender, tokens, cfg, testutil.NewSilentLogger())
}

func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, ae.Code)
}

func hash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func bcryptHash(t *testing.T, password string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)
	return string(h)
}

func pendingUser() *userEntity.User {
	return &userEntity.User{
		ID:        1,
		Name:      "John",
		Phone:     canonicalPhone,
		Password:  "hash",
		Role:      userEntity.UserRoleCustomer,
		Status:    userEntity.UserStatusPending,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
}

func activeUser(t *testing.T, password string) *userEntity.User {
	t.Helper()
	u := pendingUser()
	u.Status = userEntity.UserStatusActive
	u.Password = bcryptHash(t, password)
	return u
}

func TestRegister_CreatesPendingAccountAndSendsCode(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)
	sender := &fakeSender{}

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(nil, gorm.ErrRecordNotFound).Once()

	var created *userEntity.User
	users.On("Create", mock.Anything, mock.AnythingOfType("*entity.User")).
		Run(func(args mock.Arguments) { created = args.Get(1).(*userEntity.User) }).
		Return(nil).Once()

	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(nil, gorm.ErrRecordNotFound).Once()
	repo.On("InvalidateOTPChallenges", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(nil).Once()

	var challenge *authEntity.OTPChallenge
	repo.On("CreateOTPChallenge", mock.Anything, mock.AnythingOfType("*entity.OTPChallenge")).
		Run(func(args mock.Arguments) { challenge = args.Get(1).(*authEntity.OTPChallenge) }).
		Return(nil).Once()

	res, err := newAuthService(users, repo, sender).Register(context.Background(), &dto.RegisterRequest{
		Name:     "John",
		Phone:    "0812-3456-7890",
		Password: "password123",
	})
	require.NoError(t, err)

	require.NotNil(t, created)
	assert.Equal(t, canonicalPhone, created.Phone)
	assert.Equal(t, userEntity.UserStatusPending, created.Status)
	assert.Equal(t, userEntity.UserRoleCustomer, created.Role)
	assert.Nil(t, created.Email)
	assert.NotEqual(t, "password123", created.Password)

	assert.Equal(t, canonicalPhone, res.Phone)
	assert.Equal(t, int64(300), res.OTPExpiresIn)

	require.NotNil(t, challenge)
	assert.Equal(t, canonicalPhone, challenge.Phone)
	assert.Len(t, res.DevOTP, 6)
	assert.Equal(t, hash(res.DevOTP), challenge.CodeHash)

	assert.Equal(t, 1, sender.calls)
	assert.Equal(t, canonicalPhone, sender.to)
	assert.Contains(t, sender.lastMessage(), res.DevOTP)

	users.AssertExpectations(t)
	repo.AssertExpectations(t)
}

func TestRegister_RejectsActivePhone(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)
	active := activeUser(t, "password123")
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(active, nil)

	_, err := newAuthService(users, repo, &fakeSender{}).Register(context.Background(), &dto.RegisterRequest{
		Name: "John", Phone: canonicalPhone, Password: "password123",
	})
	assertCode(t, err, enum.CodeConflict)
}

func TestRegister_ReusesPendingAccount(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)
	sender := &fakeSender{}

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(pendingUser(), nil).Once()

	var updated *userEntity.User
	users.On("Update", mock.Anything, mock.AnythingOfType("*entity.User")).
		Run(func(args mock.Arguments) { updated = args.Get(1).(*userEntity.User) }).
		Return(nil).Once()

	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(nil, gorm.ErrRecordNotFound)
	repo.On("InvalidateOTPChallenges", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(nil)
	repo.On("CreateOTPChallenge", mock.Anything, mock.AnythingOfType("*entity.OTPChallenge")).
		Return(nil)

	_, err := newAuthService(users, repo, sender).Register(context.Background(), &dto.RegisterRequest{
		Name: "John Updated", Phone: canonicalPhone, Password: "password456",
	})
	require.NoError(t, err)

	require.NotNil(t, updated)
	assert.Equal(t, "John Updated", updated.Name)
	assert.True(t, bcrypt.CompareHashAndPassword([]byte(updated.Password), []byte("password456")) == nil)
	users.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestRegister_EnforcesResendCooldown(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(nil, gorm.ErrRecordNotFound)
	users.On("Create", mock.Anything, mock.Anything).Return(nil)
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(&authEntity.OTPChallenge{ID: 1, CreatedAt: time.Now().UTC()}, nil)

	_, err := newAuthService(users, repo, &fakeSender{}).Register(context.Background(), &dto.RegisterRequest{
		Name: "John", Phone: canonicalPhone, Password: "password123",
	})
	assertCode(t, err, enum.CodeRateLimited)
	repo.AssertNotCalled(t, "CreateOTPChallenge", mock.Anything, mock.Anything)
}

func TestRegister_ProviderFailureIsReported(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)
	sender := &fakeSender{err: errors.New("smtp down")}

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(nil, gorm.ErrRecordNotFound)
	users.On("Create", mock.Anything, mock.Anything).Return(nil)
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(nil, gorm.ErrRecordNotFound)
	repo.On("InvalidateOTPChallenges", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).Return(nil)
	repo.On("CreateOTPChallenge", mock.Anything, mock.Anything).Return(nil)

	_, err := newAuthService(users, repo, sender).Register(context.Background(), &dto.RegisterRequest{
		Name: "John", Phone: canonicalPhone, Password: "password123",
	})
	assertCode(t, err, enum.CodeProviderUnavailable)
}

func validChallenge() *authEntity.OTPChallenge {
	return &authEntity.OTPChallenge{
		ID:        3,
		Phone:     canonicalPhone,
		Purpose:   authEntity.OTPPurposeRegister,
		CodeHash:  hash("123456"),
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
		CreatedAt: time.Now().UTC(),
	}
}

func TestVerifyRegistration_ActivatesAccountAndIssuesTokens(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	user := pendingUser()
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(user, nil).Once()
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(validChallenge(), nil).Once()
	repo.On("ConsumeOTPChallenge", mock.Anything, uint(3)).Return(nil).Once()

	var updated *userEntity.User
	users.On("Update", mock.Anything, mock.AnythingOfType("*entity.User")).
		Run(func(args mock.Arguments) { updated = args.Get(1).(*userEntity.User) }).
		Return(nil).Once()
	repo.On("CreateRefreshToken", mock.Anything, mock.AnythingOfType("*entity.RefreshToken")).
		Return(nil).Once()

	res, err := newAuthService(users, repo, &fakeSender{}).VerifyRegistration(
		context.Background(), &dto.VerifyRegistrationRequest{Phone: canonicalPhone, OTP: "123456"},
	)
	require.NoError(t, err)

	require.NotNil(t, updated)
	assert.Equal(t, userEntity.UserStatusActive, updated.Status)
	assert.Equal(t, "active", res.User.Status)
	assert.NotEmpty(t, res.Token.AccessToken)
	assert.NotEmpty(t, res.Token.RefreshToken)
	assert.Equal(t, "Bearer", res.Token.TokenType)
	assert.Equal(t, int64(900), res.Token.ExpiresIn)

	repo.AssertExpectations(t)
}

func TestVerifyRegistration_WrongCode(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(pendingUser(), nil)
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(validChallenge(), nil)
	repo.On("IncrementOTPAttempts", mock.Anything, uint(3)).Return(nil).Once()

	_, err := newAuthService(users, repo, &fakeSender{}).VerifyRegistration(
		context.Background(), &dto.VerifyRegistrationRequest{Phone: canonicalPhone, OTP: "999999"},
	)
	assertCode(t, err, enum.CodeUnprocessableEntity)
	repo.AssertNotCalled(t, "ConsumeOTPChallenge", mock.Anything, mock.Anything)
}

func TestVerifyRegistration_AttemptsExhausted(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	challenge := validChallenge()
	challenge.Attempts = 5
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(pendingUser(), nil)
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(challenge, nil)

	_, err := newAuthService(users, repo, &fakeSender{}).VerifyRegistration(
		context.Background(), &dto.VerifyRegistrationRequest{Phone: canonicalPhone, OTP: "123456"},
	)
	assertCode(t, err, enum.CodeRateLimited)
}

func TestVerifyRegistration_ExpiredCode(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	challenge := validChallenge()
	challenge.ExpiresAt = time.Now().UTC().Add(-time.Second)
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(pendingUser(), nil)
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(challenge, nil)

	_, err := newAuthService(users, repo, &fakeSender{}).VerifyRegistration(
		context.Background(), &dto.VerifyRegistrationRequest{Phone: canonicalPhone, OTP: "123456"},
	)
	assertCode(t, err, enum.CodeUnprocessableEntity)
}

func TestVerifyRegistration_AlreadyActive(t *testing.T) {
	users := new(testutil.MockUserRepository)
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(activeUser(t, "password123"), nil)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).VerifyRegistration(
		context.Background(), &dto.VerifyRegistrationRequest{Phone: canonicalPhone, OTP: "123456"},
	)
	assertCode(t, err, enum.CodeConflict)
}

func TestLogin_SuccessIssuesTokens(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(activeUser(t, "password123"), nil).Once()
	repo.On("CreateRefreshToken", mock.Anything, mock.AnythingOfType("*entity.RefreshToken")).
		Return(nil).Once()

	res, err := newAuthService(users, repo, &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: "081234567890", Password: "password123"},
	)
	require.NoError(t, err)
	assert.Equal(t, canonicalPhone, res.User.Phone)
	assert.NotEmpty(t, res.Token.AccessToken)
	assert.NotEmpty(t, res.Token.RefreshToken)
	users.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestLogin_UnknownPhone(t *testing.T) {
	users := new(testutil.MockUserRepository)
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(nil, gorm.ErrRecordNotFound)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: canonicalPhone, Password: "password123"},
	)
	assertCode(t, err, enum.CodeUnauthorized)
}

func TestLogin_WrongPasswordCountsAttempt(t *testing.T) {
	users := new(testutil.MockUserRepository)
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(activeUser(t, "password123"), nil)

	var updated *userEntity.User
	users.On("Update", mock.Anything, mock.AnythingOfType("*entity.User")).
		Run(func(args mock.Arguments) { updated = args.Get(1).(*userEntity.User) }).
		Return(nil).Once()

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: canonicalPhone, Password: "wrong-password"},
	)
	assertCode(t, err, enum.CodeUnauthorized)

	require.NotNil(t, updated)
	assert.Equal(t, 1, updated.FailedLoginAttempts)
	assert.Nil(t, updated.LockedUntil)
}

func TestLogin_LocksAccountAtThreshold(t *testing.T) {
	users := new(testutil.MockUserRepository)
	user := activeUser(t, "password123")
	user.FailedLoginAttempts = 4
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(user, nil)

	var updated *userEntity.User
	users.On("Update", mock.Anything, mock.AnythingOfType("*entity.User")).
		Run(func(args mock.Arguments) { updated = args.Get(1).(*userEntity.User) }).
		Return(nil).Once()

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: canonicalPhone, Password: "wrong-password"},
	)
	assertCode(t, err, enum.CodeRateLimited)

	require.NotNil(t, updated)
	require.NotNil(t, updated.LockedUntil)
	assert.True(t, updated.LockedUntil.After(time.Now()))
}

func TestLogin_RejectsLockedAccount(t *testing.T) {
	users := new(testutil.MockUserRepository)
	user := activeUser(t, "password123")
	until := time.Now().UTC().Add(10 * time.Minute)
	user.LockedUntil = &until
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(user, nil)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: canonicalPhone, Password: "password123"},
	)
	assertCode(t, err, enum.CodeRateLimited)
	users.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestLogin_RejectsUnverifiedAccount(t *testing.T) {
	users := new(testutil.MockUserRepository)
	user := pendingUser()
	user.Password = bcryptHash(t, "password123")
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(user, nil)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: canonicalPhone, Password: "password123"},
	)
	assertCode(t, err, enum.CodeForbidden)
}

func TestRefresh_RotatesToken(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	raw := "current-refresh-token"
	repo.On("GetRefreshTokenByHash", mock.Anything, hash(raw)).Return(&authEntity.RefreshToken{
		ID:        10,
		UserID:    1,
		TokenHash: hash(raw),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}, nil).Once()
	users.On("GetByID", mock.Anything, uint(1)).Return(activeUser(t, "password123"), nil).Once()
	repo.On("RotateRefreshToken", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

	res, err := newAuthService(users, repo, &fakeSender{}).Refresh(
		context.Background(), &dto.RefreshRequest{RefreshToken: raw},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, res.Token.AccessToken)
	assert.NotEqual(t, raw, res.Token.RefreshToken)
	repo.AssertExpectations(t)
}

func TestRefresh_RejectsRevokedToken(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	revokedAt := time.Now().UTC()
	raw := "revoked-token"
	repo.On("GetRefreshTokenByHash", mock.Anything, hash(raw)).Return(&authEntity.RefreshToken{
		ID:        10,
		UserID:    1,
		RevokedAt: &revokedAt,
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}, nil)

	_, err := newAuthService(users, repo, &fakeSender{}).Refresh(
		context.Background(), &dto.RefreshRequest{RefreshToken: raw},
	)
	assertCode(t, err, enum.CodeUnauthorized)
	repo.AssertNotCalled(t, "RotateRefreshToken", mock.Anything, mock.Anything, mock.Anything)
}

func TestRefresh_RejectsUnknownToken(t *testing.T) {
	repo := new(testutil.MockAuthRepository)
	repo.On("GetRefreshTokenByHash", mock.Anything, mock.Anything).Return(nil, gorm.ErrRecordNotFound)

	_, err := newAuthService(new(testutil.MockUserRepository), repo, &fakeSender{}).Refresh(
		context.Background(), &dto.RefreshRequest{RefreshToken: "unknown"},
	)
	assertCode(t, err, enum.CodeUnauthorized)
}

func TestLogout_RevokesSingleToken(t *testing.T) {
	repo := new(testutil.MockAuthRepository)
	raw := "some-refresh-token"
	repo.On("RevokeRefreshToken", mock.Anything, hash(raw), uint(1)).Return(nil).Once()

	err := newAuthService(new(testutil.MockUserRepository), repo, &fakeSender{}).Logout(
		context.Background(), 1, &dto.LogoutRequest{RefreshToken: raw},
	)
	require.NoError(t, err)
	repo.AssertNotCalled(t, "RevokeUserRefreshTokens", mock.Anything, mock.Anything)
}

func TestLogout_RevokesEverySessionWithoutToken(t *testing.T) {
	repo := new(testutil.MockAuthRepository)
	repo.On("RevokeUserRefreshTokens", mock.Anything, uint(1)).Return(nil).Once()

	err := newAuthService(new(testutil.MockUserRepository), repo, &fakeSender{}).Logout(
		context.Background(), 1, &dto.LogoutRequest{},
	)
	require.NoError(t, err)
}

func TestMe_ReturnsProfile(t *testing.T) {
	users := new(testutil.MockUserRepository)
	users.On("GetByID", mock.Anything, uint(1)).Return(activeUser(t, "password123"), nil)

	res, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Me(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, canonicalPhone, res.Phone)
	assert.Equal(t, "active", res.Status)
	assert.Equal(t, "customer", res.Role)
}

func TestRegister_InvalidPhone(t *testing.T) {
	users := new(testutil.MockUserRepository)
	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Register(
		context.Background(),
		&dto.RegisterRequest{Name: "John", Phone: "not-a-phone", Password: "password123"},
	)
	assertCode(t, err, enum.CodeInvalidPayload)
	users.AssertNotCalled(t, "GetByPhone", mock.Anything, mock.Anything)
}

func TestRegister_DuplicateDifferentFormatConflicts(t *testing.T) {
	users := new(testutil.MockUserRepository)
	// The lookup must receive the canonical form even though the request is local format.
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(activeUser(t, "password123"), nil)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Register(
		context.Background(),
		&dto.RegisterRequest{Name: "John", Phone: "0812-3456-7890", Password: "password123"},
	)
	assertCode(t, err, enum.CodeConflict)
	users.AssertExpectations(t)
}

func TestRegister_HidesDevOTPInProduction(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)
	sender := &fakeSender{}

	cfg := testConfig()
	cfg.App.Environment = enum.PRODUCTION
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := service.NewAuthService(users, repo, sender, tokens, cfg, testutil.NewSilentLogger())

	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(nil, gorm.ErrRecordNotFound)
	users.On("Create", mock.Anything, mock.Anything).Return(nil)
	repo.On("LatestOTPChallenge", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).
		Return(nil, gorm.ErrRecordNotFound)
	repo.On("InvalidateOTPChallenges", mock.Anything, canonicalPhone, authEntity.OTPPurposeRegister).Return(nil)
	repo.On("CreateOTPChallenge", mock.Anything, mock.Anything).Return(nil)

	res, err := svc.Register(context.Background(), &dto.RegisterRequest{
		Name: "John", Phone: canonicalPhone, Password: "password123",
	})
	require.NoError(t, err)
	assert.Empty(t, res.DevOTP)
	assert.Contains(t, sender.lastMessage(), "Kode verifikasi")
}

func TestLogin_RejectsSuspendedAccount(t *testing.T) {
	users := new(testutil.MockUserRepository)
	user := activeUser(t, "password123")
	user.Status = userEntity.UserStatusSuspended
	users.On("GetByPhone", mock.Anything, canonicalPhone).Return(user, nil)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Login(
		context.Background(), &dto.LoginRequest{Phone: canonicalPhone, Password: "password123"},
	)
	assertCode(t, err, enum.CodeForbidden)
}

func TestRefresh_RejectsInactiveAccount(t *testing.T) {
	users := new(testutil.MockUserRepository)
	repo := new(testutil.MockAuthRepository)

	raw := "token-of-pending-account"
	repo.On("GetRefreshTokenByHash", mock.Anything, hash(raw)).Return(&authEntity.RefreshToken{
		ID: 5, UserID: 1, ExpiresAt: time.Now().UTC().Add(time.Hour),
	}, nil)
	users.On("GetByID", mock.Anything, uint(1)).Return(pendingUser(), nil)

	_, err := newAuthService(users, repo, &fakeSender{}).Refresh(
		context.Background(), &dto.RefreshRequest{RefreshToken: raw},
	)
	assertCode(t, err, enum.CodeUnauthorized)
	repo.AssertNotCalled(t, "RotateRefreshToken", mock.Anything, mock.Anything, mock.Anything)
}

func TestMe_AccountGone(t *testing.T) {
	users := new(testutil.MockUserRepository)
	users.On("GetByID", mock.Anything, uint(9)).Return(nil, gorm.ErrRecordNotFound)

	_, err := newAuthService(users, new(testutil.MockAuthRepository), &fakeSender{}).Me(context.Background(), 9)
	assertCode(t, err, enum.CodeUnauthorized)
}
