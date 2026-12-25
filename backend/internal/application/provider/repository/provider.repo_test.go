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
)

func newRepo(t *testing.T) repository.ProviderRepository {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	return repository.NewProviderRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())
}

func pendingProvider(ownerID uint) *entity.Provider {
	return &entity.Provider{
		Key:               "kopi-net",
		Name:              "Kopi Net",
		LegalName:         "Kopi Net Digital",
		Status:            entity.ProviderStatusPending,
		OwnerUserID:       ownerID,
		BankName:          "BCA",
		BankAccountNumber: "1234567890",
		BankAccountHolder: "Kopi Net Digital",
		ContactPhone:      "081234567890",
		AdapterKind:       entity.AdapterKindPull,
		CreatedAt:         time.Now().UTC(),
		UpdatedAt:         time.Now().UTC(),
	}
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
	require.NoError(t, repo.Update(ctx, provider))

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
	require.NoError(t, repo.Update(ctx, provider))

	other := *provider
	other.Status = entity.ProviderStatusRejected
	err := repo.Update(ctx, &other)
	assert.ErrorIs(t, err, repository.ErrNotPending)

	stored, err := repo.GetByID(ctx, provider.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProviderStatusApproved, stored.Status, "the first decision stands")
}
