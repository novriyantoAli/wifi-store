package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	"vibe-ddd-golang/internal/application/settlement/repository"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T) (repository.WithdrawalRepository, *database.Database) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	return repository.NewWithdrawalRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	), db
}

func withdrawal(providerID uint, amount int64, key string) *settlementEntity.Withdrawal {
	return &settlementEntity.Withdrawal{
		ProviderID:     providerID,
		Amount:         amount,
		Status:         settlementEntity.WithdrawalStatusRequested,
		RequestedBy:    5,
		IdempotencyKey: key,
	}
}

// A claim reserves one entry for one withdrawal, so the same earning can never be
// reserved twice. The failure must roll the whole reservation back: a withdrawal
// row without its claims would be money promised against nothing.
func TestWithdrawalRepository_ClaimsAreUniqueAndAtomic(t *testing.T) {
	repo, db := setup(t)
	ctx := context.Background()

	first := withdrawal(7, 150000, "withdraw-key-1")
	require.NoError(t, db.Transaction(ctx, func(txCtx context.Context) error {
		return repo.Create(txCtx, first, []uint{11, 12})
	}))

	second := withdrawal(7, 100000, "withdraw-key-2")
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		return repo.Create(txCtx, second, []uint{12})
	})
	assert.True(t, errors.Is(err, repository.ErrWithdrawalClaimTaken),
		"a claimed entry is unique and answers its own sentinel: %v", err)

	var count int64
	require.NoError(t, db.Model(&settlementEntity.Withdrawal{}).Count(&count).Error)
	assert.Equal(t, int64(1), count, "the failed reservation must roll back")
}

// ClaimedEntryIDs is scoped to one Provider's live withdrawals, so another
// Provider's reservation cannot reduce this Provider's available balance.
func TestWithdrawalRepository_ClaimedEntryIDsScopesByProvider(t *testing.T) {
	repo, _ := setup(t)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, withdrawal(7, 150000, "withdraw-key-1"), []uint{11, 12}))
	require.NoError(t, repo.Create(ctx, withdrawal(8, 200000, "withdraw-key-1"), []uint{21}))

	claimed, err := repo.ClaimedEntryIDs(ctx, 7)
	require.NoError(t, err)
	assert.Equal(t, map[uint]struct{}{11: {}, 12: {}}, claimed)
}

// A rejection releases the reservation, so the entries become claimable again.
func TestWithdrawalRepository_ReleaseClaims(t *testing.T) {
	repo, _ := setup(t)
	ctx := context.Background()

	w := withdrawal(7, 150000, "withdraw-key-1")
	require.NoError(t, repo.Create(ctx, w, []uint{11, 12}))
	require.NoError(t, repo.ReleaseClaims(ctx, w.ID))

	claimed, err := repo.ClaimedEntryIDs(ctx, 7)
	require.NoError(t, err)
	assert.Empty(t, claimed)
}

// A decision that matches no row is answered from the row: gone is gone, a
// stored state that moved on is a changed precondition (ADR 0008).
func TestWithdrawalRepository_DecideAnswersFromTheRow(t *testing.T) {
	repo, _ := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()

	w := withdrawal(7, 150000, "withdraw-key-1")
	require.NoError(t, repo.Create(ctx, w, []uint{11}))

	require.NoError(t, repo.Decide(ctx, w.ID,
		settlementEntity.WithdrawalStatusRequested,
		settlementEntity.WithdrawalStatusApproved, 99, now))

	stored, err := repo.GetByID(ctx, w.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.DecidedBy)
	assert.Equal(t, uint(99), *stored.DecidedBy)

	err = repo.Decide(ctx, w.ID,
		settlementEntity.WithdrawalStatusRequested,
		settlementEntity.WithdrawalStatusRejected, 99, now)
	assert.True(t, errors.Is(err, repository.ErrWithdrawalPreconditionChanged))

	err = repo.Decide(ctx, 999,
		settlementEntity.WithdrawalStatusRequested,
		settlementEntity.WithdrawalStatusApproved, 99, now)
	assert.True(t, errors.Is(err, repository.ErrWithdrawalGone))
}

// The repository, not its caller, translates each unique index into the sentinel
// that names which race was lost: the (provider, key) index is a repeated
// request, and the claim index is another withdrawal's reservation.
func TestWithdrawalRepository_KeyCollisionReportsItsSentinel(t *testing.T) {
	repo, _ := setup(t)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, withdrawal(7, 150000, "withdraw-key-1"), []uint{11}))
	err := repo.Create(ctx, withdrawal(7, 100000, "withdraw-key-1"), []uint{12})
	assert.True(t, errors.Is(err, repository.ErrWithdrawalKeyTaken),
		"a repeated key answers its own sentinel: %v", err)
}
