package integration

import (
	"context"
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
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// TestRefresh_ConcurrentRotationYieldsOneSession races the same refresh token
// against the real repository and service. Exactly one request may win; every other
// request must fail with the session error and persist no successor, so the token
// is redeemed at most once (REQ-AUTH-005, API-AUTH-005, review C2).
func TestRefresh_ConcurrentRotationYieldsOneSession(t *testing.T) {
	ctx := context.Background()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	// SQLite's in-memory database is per connection; serialize to one so every
	// goroutine sees the same schema, the way a server database serializes writes.
	gormDB := db.DB // the embedded *gorm.DB; Database.DB shadows the method name
	sqlDB, err := gormDB.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	log := testutil.NewSilentLogger()
	users := userRepo.NewUserRepository(params.Params{MainDB: db}, log)
	repo := authRepo.NewAuthRepository(params.Params{MainDB: db}, log)

	cfg := integrationAuthConfig()
	tokens := jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
	svc := authService.NewAuthService(users, repo, &capturingSender{}, tokens, cfg, db, log)

	hashed, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	require.NoError(t, err)
	require.NoError(t, users.Create(ctx, &userEntity.User{
		Name:     "Siti",
		Phone:    itPhone,
		Password: string(hashed),
		Role:     userEntity.UserRoleCustomer,
		Status:   userEntity.UserStatusActive,
	}))

	login, err := svc.Login(ctx, &authDto.LoginRequest{Phone: itPhone, Password: "password123"})
	require.NoError(t, err)
	raw := login.Token.RefreshToken
	require.NotEmpty(t, raw)

	const contenders = 8
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results []error
	)
	start := make(chan struct{})
	for range contenders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // release every goroutine at the same instant
			_, refreshErr := svc.Refresh(ctx, &authDto.RefreshRequest{RefreshToken: raw})
			mu.Lock()
			results = append(results, refreshErr)
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()

	var (
		winners  int
		rejected int
	)
	for _, refreshErr := range results {
		if refreshErr == nil {
			winners++
			continue
		}
		appErr, ok := response.As(refreshErr)
		require.True(t, ok)
		assert.Equal(t, enum.CodeUnauthorized, appErr.Code)
		assert.Equal(t, "session is no longer valid", appErr.Message)
		rejected++
	}

	assert.Equal(t, 1, winners, "exactly one rotation may win the race")
	assert.Equal(t, contenders-1, rejected, "every losing request must be rejected")

	var live int64
	require.NoError(t, db.WithContext(ctx).Model(&authEntity.RefreshToken{}).
		Where("revoked_at IS NULL").Count(&live).Error)
	assert.Equal(t, int64(1), live, "only the winner's successor may remain live")

	var total int64
	require.NoError(t, db.WithContext(ctx).Model(&authEntity.RefreshToken{}).Count(&total).Error)
	assert.Equal(t, int64(2), total, "the presented token plus exactly one successor")

	// The winner's successor is usable; the presented token stays dead.
	var successor authEntity.RefreshToken
	require.NoError(t, db.WithContext(ctx).
		Where("revoked_at IS NULL").First(&successor).Error)
	assert.False(t, successor.ExpiresAt.Before(time.Now().UTC()))

	_, err = svc.Refresh(ctx, &authDto.RefreshRequest{RefreshToken: raw})
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, enum.CodeUnauthorized, appErr.Code)
}
