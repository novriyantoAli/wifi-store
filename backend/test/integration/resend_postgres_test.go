package integration

import (
	"context"
	"fmt"
	"os"
	"sync"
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
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestResend_ConcurrentCallsMintOneCodePostgres is the Postgres counterpart of the
// SQLite resend test. SQLite ignores SELECT ... FOR UPDATE, so only a real Postgres
// proves the row lock serializes concurrent resends for one phone.
//
// Skipped unless TEST_POSTGRES_DSN points at a disposable database; CI leaves it
// unset. The test creates a uniquely numbered pending account and removes it again.
func TestResend_ConcurrentCallsMintOneCodePostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to a disposable Postgres to run the row-lock check")
	}

	gormDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:         logger.Default.LogMode(logger.Silent),
		TranslateError: true,
	})
	require.NoError(t, err)

	db := &database.Database{DB: gormDB}
	phone := fmt.Sprintf("+6281%09d", time.Now().UnixNano()%1_000_000_000)

	users := userRepo.NewUserRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())
	repo := authRepo.NewAuthRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())
	require.NoError(t, users.Create(context.Background(), &userEntity.User{
		Name: "PG Concurrency", Phone: phone, Password: "hash",
		Role: userEntity.UserRoleCustomer, Status: userEntity.UserStatusPending,
	}))

	t.Cleanup(func() {
		gormDB.Where("phone = ?", phone).Delete(&authEntity.OTPChallenge{})
		gormDB.Where("phone = ?", phone).Delete(&userEntity.User{})
	})

	cfg := integrationAuthConfig()
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, repo, &capturingSender{}, tokens, cfg, db, testutil.NewSilentLogger())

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
			_, resendErr := svc.ResendRegistrationOTP(context.Background(), &authDto.ResendOTPRequest{Phone: phone})
			mu.Lock()
			defer mu.Unlock()
			if resendErr == nil {
				succeeded++
				return
			}
			appErr, ok := response.As(resendErr)
			require.True(t, ok)
			assert.Equal(t, enum.CodeRateLimited, appErr.Code)
			throttled++
		}()
	}
	close(start)
	wg.Wait()

	assert.Equal(t, 1, succeeded, "the row lock must let exactly one resend mint a code")
	assert.Equal(t, contenders-1, throttled)

	var live int64
	require.NoError(t, gormDB.Model(&authEntity.OTPChallenge{}).
		Where("phone = ? AND purpose = ? AND consumed_at IS NULL", phone, authEntity.OTPPurposeRegister).
		Count(&live).Error)
	assert.Equal(t, int64(1), live, "Postgres must leave a single live challenge")
}
