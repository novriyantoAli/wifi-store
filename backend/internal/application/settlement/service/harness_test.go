package service_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	orderRepository "vibe-ddd-golang/internal/application/order/repository"
	orderService "vibe-ddd-golang/internal/application/order/service"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	settlementRepository "vibe-ddd-golang/internal/application/settlement/repository"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	walletRepository "vibe-ddd-golang/internal/application/wallet/repository"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const (
	testProviderID = uint(7)
	testAccountID  = uint(5)
	testBasePrice  = int64(5000)
	testFinalPrice = int64(6500)
	testHold       = 7 * 24 * time.Hour
	testThreshold  = int64(100000)
)

// stubGate is the provider approval and freeze gate. The real rule is proved in
// the provider package; here it lets a test flip the refusal.
type stubGate struct{ err error }

func (g stubGate) AssertWithdrawable(context.Context, uint) error { return g.err }

// harness wires the real settlement service, withdrawal repository, wallet
// ledger, and the order acknowledgement path over in-memory SQLite, so a balance
// proof observes what acceptance actually wrote instead of a canned entry.
type harness struct {
	t      *testing.T
	db     *database.Database
	cfg    *config.Config
	logger *zap.Logger

	repo       settlementRepository.WithdrawalRepository
	ledger     walletRepository.LedgerRepository
	wallet     walletService.WalletService
	orders     orderRepository.OrderRepository
	sink       provisioningService.ResultSink
	settlement settlementService.SettlementService
	gate       *stubGate

	keyCounter int
}

func newHarness(t *testing.T, hold time.Duration) *harness {
	t.Helper()
	return newHarnessWithRepo(t, hold, nil)
}

// newHarnessWithRepo lets a test wrap the withdrawal repository, so a lost
// conditional write or a lost claim that the sequential path cannot stage is
// answered against the real row (ADR 0008, ADR 0009).
func newHarnessWithRepo(
	t *testing.T, hold time.Duration,
	wrap func(settlementRepository.WithdrawalRepository) settlementRepository.WithdrawalRepository,
) *harness {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	logger := testutil.NewSilentLogger()
	cfg := &config.Config{}
	cfg.Marketplace.ProviderHold = hold
	cfg.Marketplace.WithdrawalThreshold = testThreshold

	p := params.Params{MainDB: db}
	ledger := walletRepository.NewLedgerRepository(p, logger)
	wallets := walletService.NewWalletService(ledger, nil, nil, nil, nil, db, cfg, logger)
	orders := orderRepository.NewOrderRepository(p, logger)
	sink := orderService.NewResultSink(
		orders, orderService.NewWalletGateway(wallets), db, logger)
	repo := settlementRepository.NewWithdrawalRepository(p, logger)
	serviceRepo := repo
	if wrap != nil {
		serviceRepo = wrap(repo)
	}
	gate := &stubGate{}
	settlement := settlementService.NewSettlementService(
		serviceRepo, ledger, orderService.NewPendingGateway(orders), gate, cfg, db, logger)

	return &harness{
		t: t, db: db, cfg: cfg, logger: logger,
		repo: repo, ledger: ledger, wallet: wallets, orders: orders,
		sink: sink, settlement: settlement, gate: gate,
	}
}

// paidOrder writes the row checkout would have written, without the Wallet debit:
// these proofs read the Provider side, and the debit is `T-007`'s.
func (h *harness) paidOrder(base, final int64) *orderEntity.Order {
	h.t.Helper()
	h.keyCounter++
	order := &orderEntity.Order{
		AccountID:        testAccountID,
		ProviderID:       testProviderID,
		ProductID:        12,
		CaptiveSessionID: "cs_01J8Z8Q3",
		BasePrice:        base,
		Margin:           final - base,
		FinalPrice:       final,
		Status:           orderEntity.OrderStatusPaid,
		IdempotencyKey:   fmt.Sprintf("key-%08d", h.keyCounter),
	}
	require.NoError(h.t, h.orders.Create(context.Background(), order))
	return order
}

// debitCheckout funds and charges the Wallet the way checkout does, so a refund
// path has the entry it reverses.
func (h *harness) debitCheckout(order *orderEntity.Order) {
	h.t.Helper()
	ctx := context.Background()
	require.NoError(h.t, h.ledger.Create(ctx, &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeAccount,
		OwnerID:       order.AccountID,
		Kind:          walletEntity.KindTopUp,
		Amount:        order.FinalPrice,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeTopUp,
		ReferenceID:   order.ID,
	}))
	_, err := h.wallet.Debit(ctx, &walletService.DebitInput{
		AccountID:   order.AccountID,
		Amount:      order.FinalPrice,
		ReferenceID: order.ID,
	})
	require.NoError(h.t, err)
}

// accepted drives the acknowledgement path's Applied outcome, which is the only
// writer of a Provider earning.
func (h *harness) accepted(order *orderEntity.Order) {
	h.t.Helper()
	require.NoError(h.t, h.sink.Applied(context.Background(),
		provisioningService.Outcome{OrderID: order.ID, Reason: "accepted"}))
}

// awaiting drives the acknowledgement path's Awaiting outcome, leaving the Order
// in provisioning with no Provider entry.
func (h *harness) awaiting(order *orderEntity.Order) {
	h.t.Helper()
	require.NoError(h.t, h.sink.Awaiting(context.Background(),
		provisioningService.Outcome{OrderID: order.ID, Reason: "router unreachable"}))
}

// seedEarning writes one earning entry directly, for the balance shapes the
// acknowledgement path cannot reach yet (a reversed earning, an old one).
func (h *harness) seedEarning(orderID uint, amount int64, availableAt time.Time) *walletEntity.LedgerEntry {
	h.t.Helper()
	entry := &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeProvider,
		OwnerID:       testProviderID,
		Kind:          walletEntity.KindEarning,
		Amount:        amount,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeOrder,
		ReferenceID:   orderID,
		AvailableAt:   &availableAt,
	}
	require.NoError(h.t, h.ledger.Create(context.Background(), entry))
	return entry
}

// seedReversal writes the compensating entry a refund after credit produces.
func (h *harness) seedReversal(orderID uint, amount int64) *walletEntity.LedgerEntry {
	h.t.Helper()
	entry := &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeProvider,
		OwnerID:       testProviderID,
		Kind:          walletEntity.KindReversal,
		Amount:        amount,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeOrder,
		ReferenceID:   orderID,
	}
	require.NoError(h.t, h.ledger.Create(context.Background(), entry))
	return entry
}

func (h *harness) balance() int64 {
	h.t.Helper()
	balance, err := h.ledger.Balance(context.Background(), walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeProvider, ID: testProviderID,
	})
	require.NoError(h.t, err)
	return balance
}

func (h *harness) withdrawalCount() int64 {
	h.t.Helper()
	var count int64
	require.NoError(h.t, h.db.Model(&settlementEntity.Withdrawal{}).Count(&count).Error)
	return count
}

func (h *harness) claimCount() int64 {
	h.t.Helper()
	var count int64
	require.NoError(h.t, h.db.Model(&settlementEntity.WithdrawalClaim{}).Count(&count).Error)
	return count
}
