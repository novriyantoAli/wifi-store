package service_test

import (
	"context"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newService(t *testing.T) (service.WalletService, repository.LedgerRepository) {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	repo := repository.NewLedgerRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
	return service.NewWalletService(repo, db, &config.Config{}, testutil.NewSilentLogger()), repo
}

func owner(ownerType entity.OwnerType, id uint) entity.LedgerOwner {
	return entity.LedgerOwner{Type: ownerType, ID: id}
}

func credit(t *testing.T, repo repository.LedgerRepository, accountID uint, amount int64) {
	t.Helper()
	require.NoError(t, repo.Create(context.Background(), &entity.LedgerEntry{
		OwnerType:     entity.OwnerTypeAccount,
		OwnerID:       accountID,
		Kind:          entity.KindTopUp,
		Amount:        amount,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeTopUp,
		ReferenceID:   11,
		CreatedAt:     time.Now().UTC(),
	}))
}

func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, ae.Code)
}

// AC-WALLET-001 through the service seam: the Wallet read returns the derived
// balance, IDR, and the explicit entry projection. The balance is the sum of the
// entries in the same response, so the two cannot disagree.
func TestWalletGet_ReturnsDerivedWallet(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 5, 50000)
	require.NoError(t, repo.Create(ctx, &entity.LedgerEntry{
		OwnerType:     entity.OwnerTypeAccount,
		OwnerID:       5,
		Kind:          entity.KindCheckout,
		Amount:        -20000,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeOrder,
		ReferenceID:   21,
		CreatedAt:     time.Now().UTC(),
	}))

	wallet, err := svc.Get(ctx, 5, 5)
	require.NoError(t, err)
	assert.Equal(t, uint(5), wallet.AccountID)
	assert.Equal(t, int64(30000), wallet.Balance)
	assert.Equal(t, "IDR", wallet.Currency)
	require.Len(t, wallet.Entries, 2)
	assert.Equal(t, "topup", wallet.Entries[0].Kind)
	assert.Equal(t, int64(50000), wallet.Entries[0].Amount)
	assert.Equal(t, "order", wallet.Entries[1].ReferenceType)
	assert.Equal(t, uint(21), wallet.Entries[1].ReferenceID)

	var sum int64
	for _, entry := range wallet.Entries {
		sum += entry.Amount
	}
	assert.Equal(t, wallet.Balance, sum, "the response balance must equal the sum of its entries")
}

// AC-WALLET-003: a Wallet is only addressable by its owning Account. The API has
// no path identity, so this guard is defence in depth for the addressable
// Customer-Service read that lands with API-WALLET-006; the reachable operation
// never accepts another Account's identifier.
func TestWallet_OtherAccountNotFound(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 2, 90000)

	wallet, err := svc.Get(ctx, 1, 2)
	assert.Nil(t, wallet)
	assertCode(t, err, enum.CodeNotFound)
}

// AC-WALLET-002 at the helper T-007 will call: an unaffordable debit returns
// INSUFFICIENT_BALANCE and writes nothing, so no Order can be built on it.
// T-007 wires order.Checkout to this method inside its own transaction.
func TestCheckout_InsufficientBalanceWritesNothing(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 5, 10000)

	res, err := svc.Debit(ctx, &service.DebitInput{
		AccountID:   5,
		Amount:      15000,
		ReferenceID: 77,
	})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeInsufficientBalance)

	balance, err := repo.Balance(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	assert.Equal(t, int64(10000), balance)

	entries, err := repo.ListEntries(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	require.Len(t, entries, 1, "the shortfall must not append a debit")
	assert.Equal(t, entity.KindTopUp, entries[0].Kind)
}

// The affordable path appends exactly one negative checkout entry and reports
// the post-debit balance.
func TestWalletDebit_AppendsCheckoutEntry(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 5, 50000)

	res, err := svc.Debit(ctx, &service.DebitInput{
		AccountID:   5,
		Amount:      20000,
		ReferenceID: 77,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(20000), res.DebitedAmount)
	assert.Equal(t, int64(30000), res.Balance)
	assert.Equal(t, int64(-20000), res.Entry.Amount)
	assert.Equal(t, "checkout", res.Entry.Kind)
	assert.Equal(t, entity.ReferenceTypeOrder.String(), res.Entry.ReferenceType)

	entries, err := repo.ListEntries(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, entity.KindCheckout, entries[1].Kind)
	assert.Equal(t, entity.ReferenceTypeOrder, entries[1].ReferenceType)
	assert.Equal(t, uint(77), entries[1].ReferenceID)
}

// A non-positive amount or missing reference is caller error and must not reach
// the ledger.
func TestWalletDebit_RejectsInvalidRequest(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 5, 50000)

	cases := []*service.DebitInput{
		nil,
		{AccountID: 0, Amount: 1000, ReferenceID: 1},
		{AccountID: 5, Amount: 0, ReferenceID: 1},
		{AccountID: 5, Amount: 1000},
	}
	for _, req := range cases {
		res, err := svc.Debit(ctx, req)
		assert.Nil(t, res)
		assertCode(t, err, enum.CodeInvalidPayload)
	}

	balance, err := repo.Balance(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	assert.Equal(t, int64(50000), balance)
}

// AC-ORDER-013 at the wallet seam: cancellation appends one positive refund for
// the Order and leaves the balance back where the checkout found it. No Provider
// Balance entry is written by a customer cancellation.
func TestWalletRefund_AppendsRefundEntry(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 5, 50000)

	_, err := svc.Debit(ctx, &service.DebitInput{AccountID: 5, Amount: 20000, ReferenceID: 77})
	require.NoError(t, err)

	res, err := svc.Refund(ctx, &service.RefundInput{
		AccountID: 5, ReferenceID: 77, Memo: "customer changed their mind",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(20000), res.RefundedAmount)
	assert.Equal(t, int64(50000), res.Balance)
	assert.Equal(t, entity.KindRefund.String(), res.Entry.Kind)
	assert.Equal(t, int64(20000), res.Entry.Amount)
	assert.Equal(t, entity.ReferenceTypeOrder.String(), res.Entry.ReferenceType)
	assert.Equal(t, uint(77), res.Entry.ReferenceID)

	entries, err := repo.ListEntries(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.Equal(t, entity.KindRefund, entries[2].Kind)
	assert.Equal(t, int64(20000), entries[2].Amount)
	assert.Equal(t, "customer changed their mind", entries[2].Memo,
		"the reason is kept on the ledger for a later read (AC-WALLET-014)")

	providerEntries, err := repo.ListEntries(ctx, owner(entity.OwnerTypeProvider, 7))
	require.NoError(t, err)
	assert.Empty(t, providerEntries, "a customer cancellation writes no Provider Balance entry")
}

// A refund with no checkout entry to reverse writes nothing and changes no balance:
// the Wallet owns the amount, so a caller cannot invent one.
func TestWalletRefund_WithoutCheckoutEntryWritesNothing(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	credit(t, repo, 5, 50000)

	_, err := svc.Refund(ctx, &service.RefundInput{
		AccountID: 5, ReferenceID: 999, Memo: "no such order",
	})
	assertCode(t, err, enum.CodeInternalError)

	balance, err := repo.Balance(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	assert.Equal(t, int64(50000), balance)
	entries, err := repo.ListEntries(ctx, owner(entity.OwnerTypeAccount, 5))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "a refund with nothing to reverse appends nothing")
}

// The acknowledgement seam writes one earning at the Order's base price and holds
// it until marketplace.provider_hold passes; the settlement derivation reads that
// instant (AC-SETTLE-001, ADR 0004).
func TestWalletCredit_WritesHeldEarning(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	repo := repository.NewLedgerRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
	cfg := &config.Config{}
	cfg.Marketplace.ProviderHold = 7 * 24 * time.Hour
	svc := service.NewWalletService(repo, db, cfg, testutil.NewSilentLogger())

	before := time.Now().UTC()
	res, err := svc.Credit(context.Background(), &service.CreditInput{
		ProviderID: 7,
		OrderID:    42,
		BasePrice:  5000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(5000), res.CreditedAmount)
	assert.Equal(t, int64(5000), res.Balance)
	assert.Equal(t, "earning", res.Entry.Kind)
	assert.Equal(t, int64(5000), res.Entry.Amount)

	entries, err := repo.ListEntries(context.Background(),
		owner(entity.OwnerTypeProvider, 7))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.NotNil(t, entries[0].AvailableAt)
	assert.WithinDuration(t, before.Add(cfg.Marketplace.ProviderHold),
		*entries[0].AvailableAt, time.Minute)
	assert.Nil(t, entries[0].ActorID, "system money carries no actor")
}

// AC-SETTLE-004: a reversal may take a Provider Balance negative, unlike a
// Wallet debit; and an Order that was never credited writes no reversal.
func TestWalletReverse_MayTakeProviderBalanceNegative(t *testing.T) {
	ctx := context.Background()
	svc, repo := newService(t)
	provider := owner(entity.OwnerTypeProvider, 7)
	require.NoError(t, repo.Create(ctx, &entity.LedgerEntry{
		OwnerType: entity.OwnerTypeProvider, OwnerID: 7,
		Kind: entity.KindEarning, Amount: 5000, Currency: entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeOrder, ReferenceID: 91,
	}))
	require.NoError(t, repo.Create(ctx, &entity.LedgerEntry{
		OwnerType: entity.OwnerTypeProvider, OwnerID: 7,
		Kind: entity.KindEarning, Amount: 5000, Currency: entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeOrder, ReferenceID: 92,
	}))

	res, err := svc.Reverse(ctx, &service.ReverseInput{
		ProviderID: 7, OrderID: 91, Memo: "customer service refund",
	})
	require.NoError(t, err)
	assert.True(t, res.Reversed)
	assert.Equal(t, int64(5000), res.ReversedAmount)
	assert.Equal(t, int64(5000), res.Balance)
	require.NotNil(t, res.Entry)
	assert.Equal(t, "reversal", res.Entry.Kind)
	assert.Equal(t, int64(-5000), res.Entry.Amount)

	// A second reversal for another credited Order after the first reduced the
	// balance still succeeds; the guard that blocks overdrawing a Wallet does not
	// apply to a Provider reversal.
	require.NoError(t, repo.Create(ctx, &entity.LedgerEntry{
		OwnerType: entity.OwnerTypeProvider, OwnerID: 7,
		Kind: entity.KindReversal, Amount: -7000, Currency: entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeOrder, ReferenceID: 999,
	}))
	res, err = svc.Reverse(ctx, &service.ReverseInput{
		ProviderID: 7, OrderID: 92, Memo: "second refund",
	})
	require.NoError(t, err)
	assert.True(t, res.Reversed)
	assert.Equal(t, int64(-7000), res.Balance)

	// An Order that was never credited has nothing to reverse.
	noEarning, err := svc.Reverse(ctx, &service.ReverseInput{
		ProviderID: 7, OrderID: 404, Memo: "never credited",
	})
	require.NoError(t, err)
	assert.False(t, noEarning.Reversed)
	assert.Nil(t, noEarning.Entry)
	assert.Equal(t, int64(-7000), noEarning.Balance)

	entries, err := repo.ListEntries(ctx, provider)
	require.NoError(t, err)
	assert.Len(t, entries, 5, "two earnings, two reversals, one seeded reversal; 404 wrote nothing")
}
