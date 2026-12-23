package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	authDto "vibe-ddd-golang/internal/application/auth/dto"
	authEntity "vibe-ddd-golang/internal/application/auth/entity"
	authRepo "vibe-ddd-golang/internal/application/auth/repository"
	authService "vibe-ddd-golang/internal/application/auth/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userRepo "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// secondCallRepo answers the pre-transaction cooldown check with "no challenge" and
// the in-transaction re-check with a fresh one. That is exactly the window a
// concurrent register opens between the fast gate and the write.
type secondCallRepo struct {
	authRepo.AuthRepository // nil: only LatestOTPChallenge is exercised here
	calls                   int
}

func (r *secondCallRepo) LatestOTPChallenge(
	_ context.Context, phone string, purpose authEntity.OTPPurpose,
) (*authEntity.OTPChallenge, error) {
	r.calls++
	if r.calls == 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return &authEntity.OTPChallenge{ID: 1, Phone: phone, Purpose: purpose, CreatedAt: time.Now().UTC()}, nil
}

func TestRegister_ConcurrentWinnerRollsBackAccountCreation(t *testing.T) {
	ctx := context.Background()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	gormDB := db.DB // the embedded *gorm.DB; Database.DB shadows the method name
	require.NoError(t, testutil.PinSQLitePool(gormDB))

	log := testutil.NewSilentLogger()
	users := userRepo.NewUserRepository(params.Params{MainDB: db}, log)
	repo := &secondCallRepo{}

	cfg := integrationAuthConfig()
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, repo, &capturingSender{}, tokens, cfg, db, log)

	_, err = svc.Register(ctx, &authDto.RegisterRequest{
		Name: "Pengganti", Phone: itPhone, Password: "hijacked123",
	})
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, enum.CodeRateLimited, appErr.Code, "the loser of the race must be throttled")

	// The failed attempt had already written the account inside its transaction;
	// rolling back means no account exists at all.
	_, err = users.GetByPhone(ctx, itPhone)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound, "the rejected register must not leave an account behind")
}

func TestRegister_ConcurrentWinnerRollsBackProfileUpdate(t *testing.T) {
	ctx := context.Background()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	gormDB := db.DB // the embedded *gorm.DB; Database.DB shadows the method name
	require.NoError(t, testutil.PinSQLitePool(gormDB))

	log := testutil.NewSilentLogger()
	users := userRepo.NewUserRepository(params.Params{MainDB: db}, log)
	require.NoError(t, users.Create(ctx, &userEntity.User{
		Name:     "Siti",
		Phone:    itPhone,
		Password: "original-hash",
		Role:     userEntity.UserRoleCustomer,
		Status:   userEntity.UserStatusPending,
	}))

	cfg := integrationAuthConfig()
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, &secondCallRepo{}, &capturingSender{}, tokens, cfg, db, log)

	_, err = svc.Register(ctx, &authDto.RegisterRequest{
		Name: "Pengganti", Phone: itPhone, Password: "hijacked123",
	})
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, enum.CodeRateLimited, appErr.Code)

	user, err := users.GetByPhone(ctx, itPhone)
	require.NoError(t, err)
	assert.Equal(t, "Siti", user.Name, "the rejected register must not rename the pending account")
	assert.Equal(t, "original-hash", user.Password, "the rejected register must not replace the password")
}

// oneShotFailSender fails the first delivery and succeeds afterwards.
type oneShotFailSender struct {
	failed bool
}

func (s *oneShotFailSender) Send(_ context.Context, _, _ string) error {
	if !s.failed {
		s.failed = true
		return errors.New("provider down")
	}
	return nil
}

// A delivery failure happens after the commit, so the pending account and its
// challenge survive and a resend completes the flow (AC-AUTH-029 / SC-004).
func TestRegister_ProviderFailureKeepsPendingAccountAndChallenge(t *testing.T) {
	ctx := context.Background()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	log := testutil.NewSilentLogger()
	users := userRepo.NewUserRepository(params.Params{MainDB: db}, log)
	repo := authRepo.NewAuthRepository(params.Params{MainDB: db}, log)

	cfg := integrationAuthConfig()
	cfg.Auth.OTPResendCooldown = 0
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, repo, &oneShotFailSender{}, tokens, cfg, db, log)

	_, err = svc.Register(ctx, &authDto.RegisterRequest{
		Name: "Siti", Phone: itPhone, Password: "password123",
	})
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, enum.CodeProviderUnavailable, appErr.Code)

	user, err := users.GetByPhone(ctx, itPhone)
	require.NoError(t, err)
	assert.Equal(t, userEntity.UserStatusPending, user.Status, "the pending account must survive delivery failure")

	_, err = repo.LatestOTPChallenge(ctx, itPhone, authEntity.OTPPurposeRegister)
	require.NoError(t, err, "the stored challenge must survive delivery failure")

	res, err := svc.ResendRegistrationOTP(ctx, &authDto.ResendOTPRequest{Phone: itPhone})
	require.NoError(t, err)
	assert.Len(t, res.DevOTP, cfg.Auth.OTPLength)
}
