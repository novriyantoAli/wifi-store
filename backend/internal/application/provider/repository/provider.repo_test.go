package repository_test

import (
	"context"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newRepo(t *testing.T) repository.ProviderRepository {
	t.Helper()
	repo, _ := newRepoWithDB(t)
	return repo
}

// newRepoWithDB also hands back the handle, so a test can delete a row the
// repository then has to report.
func newRepoWithDB(t *testing.T) (repository.ProviderRepository, *gorm.DB) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	return repository.NewProviderRepository(params.Params{MainDB: db}, testutil.NewSilentLogger()), db.DB
}

func pendingProvider(ownerID uint) *entity.Provider {
	return testutil.CreateProviderFixture("kopi-net", "Kopi Net", ownerID)
}

// A decision writes the decision columns and nothing else: a margin set after the
// request read the Provider survives, because every Product without an override
// prices from it (AC-CATALOG-005).
func TestProviderRepository_DecisionKeepsTheMargin(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	provider := pendingProvider(1)
	require.NoError(t, repo.Create(ctx, provider))

	require.NoError(t, repo.UpdateMargin(ctx, provider.ID, 2500))

	// The decision still holds the struct read before the margin changed.
	now := time.Now().UTC()
	decidedBy := uint(99)
	provider.Status = entity.ProviderStatusApproved
	provider.DecidedBy = &decidedBy
	provider.DecidedAt = &now
	provider.AdapterCertificateFingerprint = nil
	require.NoError(t, repo.Decide(ctx, provider, entity.ProviderStatusPending))

	stored, err := repo.GetByID(ctx, provider.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProviderStatusApproved, stored.Status)
	require.NotNil(t, stored.DecidedBy)
	assert.Equal(t, uint(99), *stored.DecidedBy)
	assert.NotNil(t, stored.DecidedAt, "the decision timestamp is part of the write")
	assert.Equal(t, int64(2500), stored.Margin, "a decision must not revert the Admin margin")
}

// Two decisions cannot both land: the second writes nothing and says so, which the
// service reports as the contract's 409.
func TestProviderRepository_DecisionRefusesANonPendingProvider(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	provider := pendingProvider(1)
	require.NoError(t, repo.Create(ctx, provider))

	provider.Status = entity.ProviderStatusApproved
	require.NoError(t, repo.Decide(ctx, provider, entity.ProviderStatusPending))

	other := *provider
	other.Status = entity.ProviderStatusRejected
	err := repo.Decide(ctx, &other, entity.ProviderStatusPending)
	assert.ErrorIs(t, err, repository.ErrNotPending)

	stored, err := repo.GetByID(ctx, provider.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProviderStatusApproved, stored.Status, "the first decision stands")
}

// Every write on the aggregate reports a deleted row the same way: NOT_FOUND, not a
// silent success and not a fabricated 409 (ADR 0008).
func TestProviderRepository_DeletingTheProviderReportsGone(t *testing.T) {
	ctx := context.Background()
	repo, db := newRepoWithDB(t)

	provider := pendingProvider(1)
	require.NoError(t, repo.Create(ctx, provider))
	require.NoError(t, db.Delete(&entity.Provider{}, provider.ID).Error)

	err := repo.Decide(ctx, provider, entity.ProviderStatusPending)
	assert.ErrorIs(t, err, repository.ErrProviderGone)

	err = repo.UpdateSwitches(ctx, provider.ID, true, false)
	assert.ErrorIs(t, err, repository.ErrProviderGone)

	err = repo.UpdateMargin(ctx, provider.ID, 2500)
	assert.ErrorIs(t, err, repository.ErrProviderGone)
}

// Writing the values already stored is a no-op, not a missing row: on drivers that
// count changed rows the write reports zero and the repository asks the row.
func TestProviderRepository_RewritingTheSameSwitchesIsANoOp(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	provider := pendingProvider(1)
	require.NoError(t, repo.Create(ctx, provider))

	require.NoError(t, repo.UpdateSwitches(ctx, provider.ID, true, false))
	require.NoError(t, repo.UpdateSwitches(ctx, provider.ID, true, false))

	require.NoError(t, repo.UpdateMargin(ctx, provider.ID, 2500))
	require.NoError(t, repo.UpdateMargin(ctx, provider.ID, 2500))
}
