package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/store/entity"
	"vibe-ddd-golang/internal/application/store/repository"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/helper/idgen"
	"vibe-ddd-golang/internal/pkg/portals"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newRepo(t *testing.T) repository.CaptiveSessionRepository {
	t.Helper()
	repo, _ := newRepoWithDB(t)
	return repo
}

// newRepoWithDB also hands back the handle, so a test can read the stored columns
// the repository only reports counts for.
func newRepoWithDB(t *testing.T) (repository.CaptiveSessionRepository, *gorm.DB) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	return repository.NewCaptiveSessionRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger()), db.DB
}

func newCaptiveSession(t *testing.T, providerID uint) *entity.CaptiveSession {
	t.Helper()
	return &entity.CaptiveSession{
		ID:            idgen.New(idgen.PrefixCaptiveSession),
		ProviderID:    providerID,
		PortalRuntime: portals.RuntimeBrowser,
		UserAgent:     "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0.0.0 Safari/537.36",
		ClientMAC:     "aa:bb:cc:dd:ee:ff",
		ClientIP:      "10.10.0.5",
		ExpiresAt:     time.Now().Add(30 * time.Minute),
	}
}

func TestCaptiveSessionRepository_CreateAndGet(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	session := newCaptiveSession(t, 7)
	require.NoError(t, repo.Create(ctx, session))

	got, err := repo.GetByID(ctx, session.ID)
	require.NoError(t, err)
	assert.Equal(t, session.ID, got.ID)
	assert.Equal(t, uint(7), got.ProviderID)
	// The classification and the raw header are both stored: the runtime so a
	// later read can derive handoff_allowed, the header for support.
	assert.Equal(t, portals.RuntimeBrowser, got.PortalRuntime)
	assert.Equal(t, session.UserAgent, got.UserAgent)
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", got.ClientMAC)
	assert.Equal(t, "10.10.0.5", got.ClientIP)
	assert.Zero(t, got.Rebinds)
}

func TestCaptiveSessionRepository_GetByIDUnknownIsNotFound(t *testing.T) {
	_, err := newRepo(t).GetByID(context.Background(), "cs_missing")
	assert.True(t, errors.Is(err, gorm.ErrRecordNotFound))
}

func TestCaptiveSessionRepository_RebindIncrementsOnce(t *testing.T) {
	ctx := context.Background()
	repo, db := newRepoWithDB(t)

	session := newCaptiveSession(t, 7)
	require.NoError(t, repo.Create(ctx, session))

	rebinds, err := repo.Rebind(ctx, session.ID, "11:22:33:44:55:66", "10.10.0.9", 2, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 1, rebinds)

	stored := readSession(t, db, session.ID)
	assert.Equal(t, 1, stored.Rebinds)
	assert.Equal(t, "11:22:33:44:55:66", stored.ClientMAC)
	assert.Equal(t, "10.10.0.9", stored.ClientIP)
}

// Repeating the stored client is the contract's idempotent case: no budget is
// spent, and the row still reports the count it had.
func TestCaptiveSessionRepository_RebindSameClientIsNoOp(t *testing.T) {
	ctx := context.Background()
	repo, db := newRepoWithDB(t)

	session := newCaptiveSession(t, 7)
	require.NoError(t, repo.Create(ctx, session))

	rebinds, err := repo.Rebind(ctx, session.ID, session.ClientMAC, session.ClientIP, 2, time.Now())
	require.NoError(t, err)
	assert.Zero(t, rebinds)

	stored := readSession(t, db, session.ID)
	assert.Zero(t, stored.Rebinds)
	assert.Equal(t, session.ClientMAC, stored.ClientMAC)
}

func TestCaptiveSessionRepository_RebindStopsAtBudget(t *testing.T) {
	ctx := context.Background()
	repo, db := newRepoWithDB(t)

	session := newCaptiveSession(t, 7)
	require.NoError(t, repo.Create(ctx, session))

	rebinds, err := repo.Rebind(ctx, session.ID, "11:22:33:44:55:66", "10.10.0.9", 2, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 1, rebinds)
	rebinds, err = repo.Rebind(ctx, session.ID, "11:22:33:44:55:77", "10.10.0.10", 2, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 2, rebinds)

	rebinds, err = repo.Rebind(ctx, session.ID, "11:22:33:44:55:88", "10.10.0.11", 2, time.Now())
	require.ErrorIs(t, err, repository.ErrRebindBudgetExhausted)
	assert.Equal(t, 2, rebinds)

	stored := readSession(t, db, session.ID)
	assert.Equal(t, 2, stored.Rebinds)
	assert.Equal(t, "11:22:33:44:55:77", stored.ClientMAC,
		"a refused re-bind writes neither the address nor the counter")
	assert.Equal(t, "10.10.0.10", stored.ClientIP)
}

func TestCaptiveSessionRepository_RebindExpiredSession(t *testing.T) {
	ctx := context.Background()
	repo, db := newRepoWithDB(t)

	session := newCaptiveSession(t, 7)
	session.ExpiresAt = time.Now().Add(-time.Minute)
	require.NoError(t, repo.Create(ctx, session))

	_, err := repo.Rebind(ctx, session.ID, "11:22:33:44:55:66", "10.10.0.9", 2, time.Now())
	require.ErrorIs(t, err, repository.ErrSessionExpired)

	stored := readSession(t, db, session.ID)
	assert.Equal(t, session.ClientMAC, stored.ClientMAC)
	assert.Zero(t, stored.Rebinds)
}

func TestCaptiveSessionRepository_RebindUnknownSession(t *testing.T) {
	_, err := newRepo(t).Rebind(
		context.Background(), "cs_missing", "11:22:33:44:55:66", "10.10.0.9", 2, time.Now())
	require.ErrorIs(t, err, repository.ErrSessionGone)
}

func readSession(t *testing.T, db *gorm.DB, id string) entity.CaptiveSession {
	t.Helper()
	var stored entity.CaptiveSession
	require.NoError(t, db.Where("id = ?", id).First(&stored).Error)
	return stored
}
