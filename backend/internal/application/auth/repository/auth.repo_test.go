package repository_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/auth/entity"
	"vibe-ddd-golang/internal/application/auth/repository"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const testPhone = "+6281234567890"

func newRepo(t *testing.T) repository.AuthRepository {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	return repository.NewAuthRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())
}

func TestOTPChallenge_Lifecycle(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	_, err := repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	first := &entity.OTPChallenge{
		Phone:     testPhone,
		Purpose:   entity.OTPPurposeRegister,
		CodeHash:  "hash-1",
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
		CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.CreateOTPChallenge(ctx, first))

	latest, err := repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	require.NoError(t, err)
	assert.Equal(t, first.ID, latest.ID)

	require.NoError(t, repo.IncrementOTPAttempts(ctx, first.ID))
	latest, err = repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	require.NoError(t, err)
	assert.Equal(t, 1, latest.Attempts)

	require.NoError(t, repo.IncrementOTPAttempts(ctx, first.ID))
	latest, err = repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	require.NoError(t, err)
	assert.Equal(t, 2, latest.Attempts)

	require.NoError(t, repo.ConsumeOTPChallenge(ctx, first.ID))
	_, err = repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestOTPChallenge_InvalidateSupersedesOutstanding(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	for _, hash := range []string{"hash-1", "hash-2"} {
		require.NoError(t, repo.CreateOTPChallenge(ctx, &entity.OTPChallenge{
			Phone:     testPhone,
			Purpose:   entity.OTPPurposeRegister,
			CodeHash:  hash,
			ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
			CreatedAt: time.Now().UTC(),
		}))
	}

	require.NoError(t, repo.InvalidateOTPChallenges(ctx, testPhone, entity.OTPPurposeRegister))
	_, err := repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestOTPChallenge_LatestWins(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	older := &entity.OTPChallenge{
		Phone: testPhone, Purpose: entity.OTPPurposeRegister, CodeHash: "older",
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute), CreatedAt: time.Now().UTC().Add(-time.Minute),
	}
	newer := &entity.OTPChallenge{
		Phone: testPhone, Purpose: entity.OTPPurposeRegister, CodeHash: "newer",
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute), CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.CreateOTPChallenge(ctx, older))
	require.NoError(t, repo.CreateOTPChallenge(ctx, newer))

	latest, err := repo.LatestOTPChallenge(ctx, testPhone, entity.OTPPurposeRegister)
	require.NoError(t, err)
	assert.Equal(t, "newer", latest.CodeHash)
}

func TestRefreshToken_RotateAndRevoke(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	current := &entity.RefreshToken{
		UserID:    1,
		TokenHash: "hash-current",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
		CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.CreateRefreshToken(ctx, current))

	next := &entity.RefreshToken{
		UserID:    1,
		TokenHash: "hash-next",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
		CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.RotateRefreshToken(ctx, current, next))
	assert.NotZero(t, next.ID)

	loaded, err := repo.GetRefreshTokenByHash(ctx, "hash-current")
	require.NoError(t, err)
	require.NotNil(t, loaded.RevokedAt)
	require.NotNil(t, loaded.ReplacedByHash)
	assert.Equal(t, "hash-next", *loaded.ReplacedByHash)

	require.NoError(t, repo.RevokeRefreshToken(ctx, "hash-next", 1))
	loaded, err = repo.GetRefreshTokenByHash(ctx, "hash-next")
	require.NoError(t, err)
	require.NotNil(t, loaded.RevokedAt)
}

func TestRefreshToken_RevokeOnlyOwnedTokens(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	require.NoError(t, repo.CreateRefreshToken(ctx, &entity.RefreshToken{
		UserID: 2, TokenHash: "hash-other", ExpiresAt: time.Now().UTC().Add(time.Hour),
	}))

	require.NoError(t, repo.RevokeRefreshToken(ctx, "hash-other", 1))
	loaded, err := repo.GetRefreshTokenByHash(ctx, "hash-other")
	require.NoError(t, err)
	assert.Nil(t, loaded.RevokedAt)
}

func TestRefreshToken_RevokeAllForUser(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	for _, hash := range []string{"hash-a", "hash-b"} {
		require.NoError(t, repo.CreateRefreshToken(ctx, &entity.RefreshToken{
			UserID: 3, TokenHash: hash, ExpiresAt: time.Now().UTC().Add(time.Hour),
		}))
	}

	require.NoError(t, repo.RevokeUserRefreshTokens(ctx, 3))
	for _, hash := range []string{"hash-a", "hash-b"} {
		loaded, err := repo.GetRefreshTokenByHash(ctx, hash)
		require.NoError(t, err)
		assert.NotNil(t, loaded.RevokedAt, hash)
	}
}

// A presented token can be rotated exactly once, even when two requests race
// (review C2 / requirements: concurrent rotation must not mint a second session).
func TestRefreshToken_RotationIsSingleUse(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	current := &entity.RefreshToken{
		UserID:    1,
		TokenHash: "hash-current",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
		CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.CreateRefreshToken(ctx, current))

	first := &entity.RefreshToken{
		UserID: 1, TokenHash: "hash-first", ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	require.NoError(t, repo.RotateRefreshToken(ctx, current, first))

	loser := &entity.RefreshToken{
		UserID: 1, TokenHash: "hash-loser", ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	err := repo.RotateRefreshToken(ctx, current, loser)
	assert.ErrorIs(t, err, repository.ErrRefreshTokenRevoked)

	_, err = repo.GetRefreshTokenByHash(ctx, "hash-loser")
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

// TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor forces every goroutine to
// hold the same stale `current` (revoked_at still NULL), so all of them attempt the
// conditional update and only the row-count guard decides the winner (review C2).
func TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor(t *testing.T) {
	ctx := context.Background()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)

	gormDB := db.DB // the embedded *gorm.DB; Database.DB shadows the method name
	sqlDB, err := gormDB.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1) // SQLite memory is per connection

	repo := repository.NewAuthRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())

	current := &entity.RefreshToken{
		UserID:    1,
		TokenHash: "hash-current",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
		CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.CreateRefreshToken(ctx, current))

	const contenders = 8
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
		rejected  int
	)
	start := make(chan struct{})
	for i := range contenders {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			next := &entity.RefreshToken{
				UserID:    1,
				TokenHash: fmt.Sprintf("hash-next-%d", i),
				ExpiresAt: time.Now().UTC().Add(time.Hour),
				CreatedAt: time.Now().UTC(),
			}
			<-start
			err := repo.RotateRefreshToken(ctx, current, next)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				successes++
			case errors.Is(err, repository.ErrRefreshTokenRevoked):
				rejected++
			default:
				t.Errorf("unexpected rotation error: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	assert.Equal(t, 1, successes, "one conditional update may affect a row")
	assert.Equal(t, contenders-1, rejected)

	var live int64
	require.NoError(t, db.WithContext(ctx).Model(&entity.RefreshToken{}).
		Where("revoked_at IS NULL").Count(&live).Error)
	assert.Equal(t, int64(1), live)
}
