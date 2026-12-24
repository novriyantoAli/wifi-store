package repository_test

import (
	"context"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func newRepo(t *testing.T) (repository.LedgerRepository, *database.Database) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	return repository.NewLedgerRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	), db
}

func owner(ownerType entity.OwnerType, id uint) entity.LedgerOwner {
	return entity.LedgerOwner{Type: ownerType, ID: id}
}

func entry(ownerType entity.OwnerType, ownerID uint, kind entity.LedgerKind,
	amount int64, refType entity.ReferenceType, refID uint,
) *entity.LedgerEntry {
	return &entity.LedgerEntry{
		OwnerType:     ownerType,
		OwnerID:       ownerID,
		Kind:          kind,
		Amount:        amount,
		Currency:      entity.CurrencyIDR,
		ReferenceType: refType,
		ReferenceID:   refID,
		CreatedAt:     time.Now().UTC(),
	}
}

// AC-WALLET-001: the balance is exactly the sum of the owner's entries. There is
// no balance column to drift from them, and another owner's entries never count.
func TestLedger_BalanceIsSumOfEntries(t *testing.T) {
	ctx := context.Background()
	repo, _ := newRepo(t)

	seed := []*entity.LedgerEntry{
		entry(entity.OwnerTypeAccount, 5, entity.KindTopUp, 50000, entity.ReferenceTypeTopUp, 11),
		entry(entity.OwnerTypeAccount, 5, entity.KindCheckout, -20000, entity.ReferenceTypeOrder, 21),
		entry(entity.OwnerTypeAccount, 5, entity.KindAdjustment, 5000, entity.ReferenceTypeAdjustment, 31),
		entry(entity.OwnerTypeProvider, 9, entity.KindEarning, 17500, entity.ReferenceTypeOrder, 21),
	}
	for _, e := range seed {
		require.NoError(t, repo.Create(ctx, e))
	}

	balance, err := repo.Balance(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	assert.Equal(t, int64(35000), balance)

	providerBalance, err := repo.Balance(ctx, owner(entity.OwnerTypeProvider, 9))
	require.NoError(t, err)
	assert.Equal(t, int64(17500), providerBalance)

	entries, err := repo.ListEntries(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	require.Len(t, entries, 3)

	var sum int64
	for i := range entries {
		sum += entries[i].Amount
	}
	assert.Equal(t, balance, sum, "the balance must be the sum of the listed entries")
}

// The unique owner/reference/kind key makes replaying the same money a database
// conflict instead of a second credit.
func TestLedger_DuplicateReferenceRejected(t *testing.T) {
	ctx := context.Background()
	repo, _ := newRepo(t)

	first := entry(entity.OwnerTypeAccount, 5, entity.KindTopUp, 50000, entity.ReferenceTypeTopUp, 11)
	require.NoError(t, repo.Create(ctx, first))

	duplicate := entry(entity.OwnerTypeAccount, 5, entity.KindTopUp, 50000, entity.ReferenceTypeTopUp, 11)
	require.Error(t, repo.Create(ctx, duplicate))

	balance, err := repo.Balance(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	assert.Equal(t, int64(50000), balance)

	// A different kind on the same reference is a different movement and is
	// allowed; that is how a refund/reversal can point at the same Order.
	other := entry(entity.OwnerTypeAccount, 5, entity.KindReversal, -50000, entity.ReferenceTypeTopUp, 11)
	require.NoError(t, repo.Create(ctx, other))
}

// AC-WALLET-014's log half: the append log names only ids, kind, and amount. An
// operator memo and actor id on the entry never reach the log.
func TestLedger_WriteLogCarriesNoSensitiveFields(t *testing.T) {
	ctx := context.Background()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	core, observed := observer.New(zap.InfoLevel)
	repo := repository.NewLedgerRepository(
		params.Params{MainDB: db}, zap.New(core),
	)

	actor := uint(99)
	memo := "operator note: do not log this"
	require.NoError(t, repo.Create(ctx, &entity.LedgerEntry{
		OwnerType:     entity.OwnerTypeAccount,
		OwnerID:       5,
		Kind:          entity.KindAdjustment,
		Amount:        12500,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeAdjustment,
		ReferenceID:   31,
		ActorID:       &actor,
		Memo:          memo,
		CreatedAt:     time.Now().UTC(),
	}))

	logs := observed.All()
	require.NotEmpty(t, logs)
	for _, logged := range logs {
		assert.NotContains(t, logged.Message, memo)
		for key := range logged.ContextMap() {
			assert.NotContains(t, key, "memo")
			assert.NotContains(t, key, "actor")
		}
	}
}
