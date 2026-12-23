package integration

import (
	"context"
	"sync"
	"testing"

	authDto "vibe-ddd-golang/internal/application/auth/dto"
	authEntity "vibe-ddd-golang/internal/application/auth/entity"
	authRepo "vibe-ddd-golang/internal/application/auth/repository"
	authService "vibe-ddd-golang/internal/application/auth/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userRepo "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pendingAccount wires the real repositories, the real transaction seam, and a
// pending account for itPhone; it returns everything a resend test needs.
func pendingAccount(t *testing.T, maxOpenConns int) (
	authService.AuthService, authRepo.AuthRepository, *databaseHandle,
) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	gormDB := db.DB // the embedded *gorm.DB; Database.DB shadows the method name
	sqlDB, err := gormDB.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(maxOpenConns)

	log := testutil.NewSilentLogger()
	users := userRepo.NewUserRepository(params.Params{MainDB: db}, log)
	repo := authRepo.NewAuthRepository(params.Params{MainDB: db}, log)

	require.NoError(t, users.Create(context.Background(), &userEntity.User{
		Name:     "Siti",
		Phone:    itPhone,
		Password: "hash",
		Role:     userEntity.UserRoleCustomer,
		Status:   userEntity.UserStatusPending,
	}))

	cfg := integrationAuthConfig()
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, repo, &capturingSender{}, tokens, cfg, db, log)
	return svc, repo, &databaseHandle{db: db}
}

type databaseHandle struct {
	db *database.Database
}

func liveChallenges(t *testing.T, h *databaseHandle) int64 {
	t.Helper()
	var n int64
	require.NoError(t, h.db.DB.Model(&authEntity.OTPChallenge{}).
		Where("phone = ? AND purpose = ? AND consumed_at IS NULL", itPhone, authEntity.OTPPurposeRegister).
		Count(&n).Error)
	return n
}

// A second resend inside the cooldown is throttled and the first code stays the only
// live one (REQ-AUTH-003: at most one outstanding challenge).
func TestResend_SecondCallWithinCooldownKeepsOneLiveChallenge(t *testing.T) {
	ctx := context.Background()
	svc, _, h := pendingAccount(t, 1)

	first, err := svc.ResendRegistrationOTP(ctx, &authDto.ResendOTPRequest{Phone: itPhone})
	require.NoError(t, err)
	require.NotEmpty(t, first.DevOTP)
	assert.Equal(t, int64(1), liveChallenges(t, h))

	_, err = svc.ResendRegistrationOTP(ctx, &authDto.ResendOTPRequest{Phone: itPhone})
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, enum.CodeRateLimited, appErr.Code)

	// Still exactly one live code: the throttled call minted nothing.
	assert.Equal(t, int64(1), liveChallenges(t, h))
}

// Concurrent resends must not leave two live codes. The winner mints one code; every
// other caller is throttled after blocking on the account lock and re-checking the
// cooldown inside the transaction (ADR 0002). The row lock itself is a Postgres
// behavior; this test proves the re-check-in-transaction ordering.
func TestResend_ConcurrentCallsMintOneCode(t *testing.T) {
	ctx := context.Background()
	svc, _, h := pendingAccount(t, 1)

	const contenders = 6
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		succeeded int
		throttled int
	)
	start := make(chan struct{})
	for range contenders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.ResendRegistrationOTP(ctx, &authDto.ResendOTPRequest{Phone: itPhone})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				succeeded++
				return
			}
			appErr, ok := response.As(err)
			require.True(t, ok)
			assert.Equal(t, enum.CodeRateLimited, appErr.Code)
			throttled++
		}()
	}
	close(start)
	wg.Wait()

	assert.Equal(t, 1, succeeded, "only one resend may mint a code")
	assert.Equal(t, contenders-1, throttled)
	assert.Equal(t, int64(1), liveChallenges(t, h), "no second live challenge may survive")
}
