package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	catalogDto "vibe-ddd-golang/internal/application/catalog/dto"
	catalogEntity "vibe-ddd-golang/internal/application/catalog/entity"
	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/repository"
	"vibe-ddd-golang/internal/application/order/service"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	walletRepository "vibe-ddd-golang/internal/application/wallet/repository"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	testAccount      = uint(5)
	testOtherAccount = uint(6)
	testProviderID   = uint(7)
	testProductID    = uint(12)
	testSessionID    = "cs_01J8Z8Q3"
)

type fakeCatalog struct {
	quote *catalogDto.PriceQuote
	err   error
	calls int
}

func (f *fakeCatalog) Price(_ context.Context, _ uint) (*catalogDto.PriceQuote, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.quote, nil
}

type fakeProviders struct {
	err            error
	calls          int
	memberProvider uint
	memberErr      error
	memberCalls    int
}

func (f *fakeProviders) Sellable(_ context.Context, _ uint) error {
	f.calls++
	return f.err
}

func (f *fakeProviders) MemberProviderID(_ context.Context, _ uint) (uint, error) {
	f.memberCalls++
	if f.memberErr != nil {
		return 0, f.memberErr
	}
	return f.memberProvider, nil
}

type fakeSessions struct {
	err   error
	calls int
}

func (f *fakeSessions) RequireLiveForCheckout(
	_ context.Context, _ string, _ uint,
) (*service.SessionFacts, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &service.SessionFacts{ClientMAC: "aa:bb:cc:dd:ee:ff"}, nil
}

// fakeProvisioning is the provisioning gateway double. The default does nothing,
// so the T-007 checkout tests keep seeing the Order exactly as it committed; a
// test that exercises provisioning supplies hooks.
type fakeProvisioning struct {
	prepared   []provisioningService.PrepareInput
	dispatched []uint
	onPrepare  func(context.Context, *provisioningService.PrepareInput) error
	onDispatch func(context.Context, uint) error
	onRelease  func(context.Context, uint) error
	onRebind   func(context.Context, uint, string) error
	credential func(context.Context, uint) (*provisioningService.CredentialView, error)
	released   []uint
}

func (f *fakeProvisioning) Prepare(
	ctx context.Context, input *provisioningService.PrepareInput,
) error {
	f.prepared = append(f.prepared, *input)
	if f.onPrepare != nil {
		return f.onPrepare(ctx, input)
	}
	return nil
}

func (f *fakeProvisioning) Dispatch(ctx context.Context, orderID uint) error {
	f.dispatched = append(f.dispatched, orderID)
	if f.onDispatch != nil {
		return f.onDispatch(ctx, orderID)
	}
	return nil
}

func (f *fakeProvisioning) Release(ctx context.Context, orderID uint) error {
	f.released = append(f.released, orderID)
	if f.onRelease != nil {
		return f.onRelease(ctx, orderID)
	}
	return nil
}

func (f *fakeProvisioning) Credential(
	ctx context.Context, orderID uint,
) (*provisioningService.CredentialView, error) {
	if f.credential != nil {
		return f.credential(ctx, orderID)
	}
	return nil, nil
}

func (f *fakeProvisioning) Rebind(ctx context.Context, orderID uint, mac string) (bool, error) {
	if f.onRebind != nil {
		if err := f.onRebind(ctx, orderID, mac); err != nil {
			return false, err
		}
	}
	return false, nil
}

type harness struct {
	svc       service.OrderService
	orders    repository.OrderRepository
	ledger    walletRepository.LedgerRepository
	wallet    walletService.WalletService
	cfg       *config.Config
	catalog   *fakeCatalog
	providers *fakeProviders
	sessions  *fakeSessions
	provision *fakeProvisioning
	db        *database.Database
	creditRef uint
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWithOrders(t, nil)
}

// newHarnessWithOrders lets a test wrap the real repository, so a rule the service
// applies to a miss the harness cannot stage (a lost conditional move) is exercised
// against the real one for everything else.
func newHarnessWithOrders(
	t *testing.T, wrap func(repository.OrderRepository) repository.OrderRepository,
) *harness {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	logger := testutil.NewSilentLogger()
	cfg := &config.Config{}
	cfg.Marketplace.AdjustmentCap = 250000
	orders := repository.NewOrderRepository(params.Params{MainDB: db}, logger)
	ledger := walletRepository.NewLedgerRepository(params.Params{MainDB: db}, logger)
	users := userRepository.NewUserRepository(params.Params{MainDB: db}, logger)
	wallets := walletService.NewWalletService(ledger, nil, nil, nil, nil, db, cfg, logger)

	catalog := &fakeCatalog{quote: defaultQuote()}
	providers := &fakeProviders{}
	sessions := &fakeSessions{}
	provision := &fakeProvisioning{}
	serviceOrders := repository.OrderRepository(orders)
	if wrap != nil {
		serviceOrders = wrap(orders)
	}
	svc := service.NewOrderService(
		serviceOrders,
		service.NewWalletGateway(wallets),
		catalog,
		providers,
		sessions,
		provision,
		service.NewAccountGateway(users),
		cfg,
		db,
		logger,
	)

	return &harness{
		svc:       svc,
		orders:    orders,
		ledger:    ledger,
		wallet:    wallets,
		cfg:       cfg,
		catalog:   catalog,
		providers: providers,
		sessions:  sessions,
		provision: provision,
		db:        db,
	}
}

// defaultQuote is both lifetimes the catalog reports: the snapshot an Order stores
// and the live facts checkout gates and renders on.
func defaultQuote() *catalogDto.PriceQuote {
	return &catalogDto.PriceQuote{
		Snapshot: catalogDto.PriceSnapshot{
			BasePrice:  5000,
			Margin:     1500,
			FinalPrice: 6500,
		},
		ProductID:     testProductID,
		ProviderID:    testProviderID,
		ProductName:   "Harian 10 Mbps",
		ProductStatus: catalogEntity.ProductStatusPublished.String(),
		ProviderKey:   "kopi-net",
		ProviderName:  "Kopi Net",
	}
}

func (h *harness) credit(t *testing.T, accountID uint, amount int64) {
	t.Helper()
	h.creditRef++
	require.NoError(t, h.ledger.Create(context.Background(), &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeAccount,
		OwnerID:       accountID,
		Kind:          walletEntity.KindTopUp,
		Amount:        amount,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeTopUp,
		ReferenceID:   h.creditRef,
	}))
}

func (h *harness) checkoutRequest() *dto.CheckoutRequest {
	return &dto.CheckoutRequest{ProductID: testProductID, CaptiveSessionID: testSessionID}
}

func (h *harness) count(t *testing.T, model any) int64 {
	t.Helper()
	var count int64
	require.NoError(t, h.db.DB.Model(model).Count(&count).Error)
	return count
}

func (h *harness) entries(t *testing.T, accountID uint) []walletEntity.LedgerEntry {
	t.Helper()
	entries, err := h.ledger.ListEntries(context.Background(), walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: accountID,
	})
	require.NoError(t, err)
	return entries
}

func (h *harness) checkout(t *testing.T, accountID uint, key string) *dto.OrderResponse {
	t.Helper()
	res, err := h.svc.Checkout(context.Background(), accountID, key, h.checkoutRequest())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NotNil(t, res.Order)
	return res.Order
}

func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, appErr.Code)
}

// AC-ORDER-001: a sufficient balance and a purchasable Product store one paid
// Order, append its first timeline row, and write exactly one debit.
func TestCheckout_CreatesPaidOrderAndSingleDebit(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)

	res, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)
	require.False(t, res.Replayed)
	require.NotNil(t, res.Order)

	assert.Equal(t, "paid", res.Order.Status)
	assert.Equal(t, int64(6500), res.Order.FinalPrice)
	assert.Equal(t, "Harian 10 Mbps", res.Order.Product.Name)
	assert.Equal(t, "kopi-net", res.Order.Provider.Key)
	assert.Equal(t, "Kopi Net", res.Order.Provider.Name)
	require.Len(t, res.Order.Timeline, 1)
	assert.Equal(t, "paid", res.Order.Timeline[0].Status)

	assert.Equal(t, int64(1), h.count(t, &entity.Order{}))
	assert.Equal(t, int64(1), h.count(t, &entity.OrderEvent{}))

	entries := h.entries(t, testAccount)
	require.Len(t, entries, 2)
	checkouts := 0
	for _, entry := range entries {
		if entry.Kind == walletEntity.KindCheckout {
			checkouts++
			assert.Equal(t, int64(-6500), entry.Amount)
			assert.Equal(t, res.Order.ID, entry.ReferenceID)
		}
	}
	assert.Equal(t, 1, checkouts)
}

func TestCheckout_RejectsInvalidIdempotencyKey(t *testing.T) {
	h := newHarness(t)
	h.credit(t, testAccount, 50000)

	for _, key := range []string{"", "short", strings.Repeat("k", 129)} {
		res, err := h.svc.Checkout(
			context.Background(), testAccount, key, h.checkoutRequest())
		assert.Nil(t, res, key)
		assertCode(t, err, enum.CodeInvalidPayload)
	}
	assert.Equal(t, int64(0), h.count(t, &entity.Order{}))
	assert.Len(t, h.entries(t, testAccount), 1, "validation writes no ledger entry")
}

// API-ORDER-001's body bounds are the trimmed values the contract states: a session id
// one rune over the bound is refused, and one padded with whitespace is accepted
// because the stored id is the trimmed one.
func TestCheckout_BodyBoundsApplyToTheTrimmedValue(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)

	bounded := strings.Repeat("s", 32)
	res, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", &dto.CheckoutRequest{
		ProductID:        testProductID,
		CaptiveSessionID: "  " + bounded + "  ",
	})
	require.NoError(t, err, "32 trimmed characters are within the bound")
	assert.Equal(t, bounded, res.Order.CaptiveSessionID, "the stored id is the trimmed one")

	res, err = h.svc.Checkout(ctx, testAccount, "checkout-key-2", &dto.CheckoutRequest{
		ProductID:        testProductID,
		CaptiveSessionID: strings.Repeat("s", 33),
	})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeInvalidPayload)
}

// AC-ORDER-003: the same key and intent returns the stored Order and leaves the
// Wallet debited once.
func TestCheckout_IdempotentReplay(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)

	first, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)

	second, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.True(t, second.Replayed)
	assert.Equal(t, first.Order.ID, second.Order.ID)
	assert.Equal(t, int64(1), h.count(t, &entity.Order{}))
	assert.Equal(t, int64(1), h.count(t, &entity.OrderEvent{}))

	checkouts := 0
	for _, entry := range h.entries(t, testAccount) {
		if entry.Kind == walletEntity.KindCheckout {
			checkouts++
		}
	}
	assert.Equal(t, 1, checkouts)
}

// AC-ORDER-004: the same key with a different Product or session is
// IDEMPOTENCY_CONFLICT and writes no second debit.
func TestCheckout_IdempotencyConflict(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	_, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)

	cases := []*dto.CheckoutRequest{
		{ProductID: testProductID + 1, CaptiveSessionID: testSessionID},
		{ProductID: testProductID, CaptiveSessionID: "cs_01J8Z8Q4"},
	}
	for _, req := range cases {
		res, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", req)
		assert.Nil(t, res)
		assertCode(t, err, enum.CodeIdempotencyConflict)
	}

	assert.Equal(t, int64(1), h.count(t, &entity.Order{}))
	checkouts := 0
	for _, entry := range h.entries(t, testAccount) {
		if entry.Kind == walletEntity.KindCheckout {
			checkouts++
		}
	}
	assert.Equal(t, 1, checkouts)
}

// AC-CATALOG-004: an unknown Product is NOT_FOUND before anything is written.
// racingKeyRepo stages the unique-index race: the loser's read misses because the
// winner committed after it, and the insert then reports the key as taken. The
// winner's row is visible again by the resolution read, which is what makes the
// stored Order the answer.
type racingKeyRepo struct {
	repository.OrderRepository
	hideNextRead bool
	taken        bool
}

func (r *racingKeyRepo) Create(ctx context.Context, order *entity.Order) error {
	if r.taken {
		return repository.ErrIdempotencyKeyTaken
	}
	return r.OrderRepository.Create(ctx, order)
}

func (r *racingKeyRepo) FindByAccountAndKey(
	ctx context.Context, accountID uint, key string,
) (*entity.Order, error) {
	if r.hideNextRead {
		r.hideNextRead = false
		return nil, gorm.ErrRecordNotFound
	}
	return r.OrderRepository.FindByAccountAndKey(ctx, accountID, key)
}

// AC-ORDER-003/004 at the race: a checkout that loses the unique index answers from
// the stored Order — a replay for the same intent, IDEMPOTENCY_CONFLICT for a
// different one — and never debits twice. The PostgreSQL proof is `T-013`'s; this
// pins the resolution the loser runs on any driver.
func TestCheckout_LostKeyRaceResolvesTheStoredOrder(t *testing.T) {
	cases := []struct {
		name       string
		request    *dto.CheckoutRequest
		replayed   bool
		wantCode   enum.ResultCode
		why        string
		wantOrders int64
	}{
		{
			name:       "same intent replays the winner",
			request:    &dto.CheckoutRequest{ProductID: testProductID, CaptiveSessionID: testSessionID},
			replayed:   true,
			why:        "the key names one intent, so the stored Order is the answer",
			wantOrders: 1,
		},
		{
			name:       "different session conflicts",
			request:    &dto.CheckoutRequest{ProductID: testProductID, CaptiveSessionID: "cs_01J8Z8Q4"},
			wantCode:   enum.CodeIdempotencyConflict,
			why:        "the same key cannot buy a second intent",
			wantOrders: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			trace := &racingKeyRepo{}
			h := newHarnessWithOrders(t, func(inner repository.OrderRepository) repository.OrderRepository {
				trace.OrderRepository = inner
				return trace
			})
			h.credit(t, testAccount, 50000)

			// The winner commits first, with its own debit, outside the loser's
			// transaction.
			winner := &entity.Order{
				AccountID:        testAccount,
				ProviderID:       testProviderID,
				ProductID:        testProductID,
				CaptiveSessionID: testSessionID,
				BasePrice:        5000,
				Margin:           1500,
				FinalPrice:       6500,
				Status:           entity.OrderStatusPaid,
				IdempotencyKey:   "checkout-key-1",
			}
			require.NoError(t, h.orders.Create(ctx, winner))
			require.NoError(t, h.orders.AppendEvent(ctx, &entity.OrderEvent{
				OrderID: winner.ID, Status: entity.OrderStatusPaid, Note: "order paid", At: time.Now().UTC(),
			}))
			require.NoError(t, h.ledger.Create(ctx, &walletEntity.LedgerEntry{
				OwnerType:     walletEntity.OwnerTypeAccount,
				OwnerID:       testAccount,
				Kind:          walletEntity.KindCheckout,
				Amount:        -6500,
				Currency:      walletEntity.CurrencyIDR,
				ReferenceType: walletEntity.ReferenceTypeOrder,
				ReferenceID:   winner.ID,
			}))

			// Our read misses the winner, and our insert collides with it: the
			// window the unique index exists for.
			trace.hideNextRead = true
			trace.taken = true

			res, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", tc.request)
			if tc.wantCode != "" {
				assert.Nil(t, res)
				assertCode(t, err, tc.wantCode)
			} else {
				require.NoError(t, err, tc.why)
				require.NotNil(t, res)
				assert.Equal(t, tc.replayed, res.Replayed, tc.why)
				assert.Equal(t, winner.ID, res.Order.ID, tc.why)
			}

			assert.Equal(t, tc.wantOrders, h.count(t, &entity.Order{}))
			checkouts := 0
			balance := int64(0)
			for _, entry := range h.entries(t, testAccount) {
				balance += entry.Amount
				if entry.Kind == walletEntity.KindCheckout {
					checkouts++
				}
			}
			assert.Equal(t, 1, checkouts, "the loser never debits")
			assert.Equal(t, int64(43500), balance, "one debit for one Order")
		})
	}
}

func TestCheckout_UnknownProductNotFound(t *testing.T) {
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	h.catalog.err = response.NewNotFoundException("product not found")

	res, err := h.svc.Checkout(context.Background(), testAccount, "checkout-key-1", h.checkoutRequest())
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeNotFound)
	assert.Equal(t, int64(0), h.count(t, &entity.Order{}))
	assert.Len(t, h.entries(t, testAccount), 1)
}

func TestCheckout_ArchivedProductIsUnavailable(t *testing.T) {
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	h.catalog.quote.ProductStatus = catalogEntity.ProductStatusArchived.String()

	res, err := h.svc.Checkout(context.Background(), testAccount, "checkout-key-1", h.checkoutRequest())
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeProductUnavailable)
	assert.Equal(t, int64(0), h.count(t, &entity.Order{}))
	assert.Zero(t, h.providers.calls, "an archived Product is refused before the Provider gate")
	assert.Zero(t, h.sessions.calls)
}

// AC-PROV-002's checkout half: an unapproved or suspended Provider is
// PRODUCT_UNAVAILABLE, and nothing is written.
func TestCheckout_UnapprovedProviderRejected(t *testing.T) {
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	h.providers.err = response.NewProductUnavailableException("provider is not available")

	res, err := h.svc.Checkout(context.Background(), testAccount, "checkout-key-1", h.checkoutRequest())
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeProductUnavailable)
	assert.Equal(t, int64(0), h.count(t, &entity.Order{}))
	assert.Zero(t, h.sessions.calls)
	assert.Len(t, h.entries(t, testAccount), 1)
}

// AC-CATALOG-009: the debit equals the final_price the Storefront displayed at
// checkout time.
func TestCheckout_ChargesDisplayedFinalPrice(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	h.catalog.quote.Snapshot.FinalPrice = 7000

	order := h.checkout(t, testAccount, "checkout-key-1")
	assert.Equal(t, int64(7000), order.FinalPrice)

	entries := h.entries(t, testAccount)
	require.Len(t, entries, 2)
	assert.Equal(t, walletEntity.KindCheckout, entries[1].Kind)
	assert.Equal(t, int64(-7000), entries[1].Amount)

	balance, err := h.ledger.Balance(ctx, walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: testAccount,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(43000), balance)
}

// AC-CATALOG-008: a later price change never rewrites the stored snapshot, and a
// replay renders the original numbers.
func TestOrder_SnapshotUnaffectedByPriceChange(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 100000)
	created := h.checkout(t, testAccount, "checkout-key-1")

	h.catalog.quote.Snapshot.BasePrice = 9000
	h.catalog.quote.Snapshot.Margin = 2000
	h.catalog.quote.Snapshot.FinalPrice = 11000

	stored, err := h.orders.GetByAccountAndID(ctx, testAccount, created.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(5000), stored.BasePrice)
	assert.Equal(t, int64(1500), stored.Margin)
	assert.Equal(t, int64(6500), stored.FinalPrice)

	replayed, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)
	assert.True(t, replayed.Replayed)
	assert.Equal(t, int64(5000), replayed.Order.BasePrice)
	assert.Equal(t, int64(1500), replayed.Order.Margin)
	assert.Equal(t, int64(6500), replayed.Order.FinalPrice)
}

// AC-CATALOG-004's replay half: an Order accepted before its Product was
// archived is still returned for the same key, with the original snapshot and no
// second debit.
func TestCheckout_ReplayAfterProductArchived(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)

	first, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)
	require.False(t, first.Replayed)

	h.catalog.quote.ProductStatus = catalogEntity.ProductStatusArchived.String()

	replayed, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	require.NoError(t, err)
	require.NotNil(t, replayed)
	assert.True(t, replayed.Replayed)
	assert.Equal(t, first.Order.ID, replayed.Order.ID)
	assert.Equal(t, int64(5000), replayed.Order.BasePrice)
	assert.Equal(t, int64(1500), replayed.Order.Margin)
	assert.Equal(t, int64(6500), replayed.Order.FinalPrice)

	assert.Equal(t, int64(1), h.count(t, &entity.Order{}))
	assert.Equal(t, int64(1), h.count(t, &entity.OrderEvent{}))

	checkouts := 0
	for _, entry := range h.entries(t, testAccount) {
		if entry.Kind == walletEntity.KindCheckout {
			checkouts++
		}
	}
	assert.Equal(t, 1, checkouts, "a replay writes no second debit")
}

// AC-STORE-007's checkout half: an expired session is 410 and no Order or debit
// survives.
func TestCheckout_ExpiredSessionLeavesNoOrder(t *testing.T) {
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	h.sessions.err = response.NewCaptiveSessionExpiredException("captive session expired")

	res, err := h.svc.Checkout(context.Background(), testAccount, "checkout-key-1", h.checkoutRequest())
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeCaptiveSessionExpired)
	assert.Equal(t, int64(0), h.count(t, &entity.Order{}))
	assert.Len(t, h.entries(t, testAccount), 1)
}

// AC-WALLET-002: a shortfall rolls the Order insert and the debit back together,
// so no Order exists and the balance is unchanged.
func TestCheckout_InsufficientBalanceLeavesNoOrder(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 1000)

	res, err := h.svc.Checkout(ctx, testAccount, "checkout-key-1", h.checkoutRequest())
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeInsufficientBalance)
	assert.Equal(t, int64(0), h.count(t, &entity.Order{}))
	assert.Equal(t, int64(0), h.count(t, &entity.OrderEvent{}))

	balance, err := h.ledger.Balance(ctx, walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: testAccount,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1000), balance)
	assert.Len(t, h.entries(t, testAccount), 1)
}

// AC-STORE-010 and AC-STORE-011 are proved end to end in
// test/integration/order_test.go: the tokens there come from the portal's own
// registration and OTP verification, so a service-level call cannot stand in for
// them.

// The contract's failure table is the precedence: a request that fails two conditions
// answers the earlier one. A short balance with an expired session is 410, never 402,
// and an archived Product is refused before the session is read at all.
func TestCheckout_RefusalsFollowContractPrecedence(t *testing.T) {
	expired := func(s *fakeSessions) {
		s.err = response.NewCaptiveSessionExpiredException("captive session expired")
	}

	cases := []struct {
		name      string
		key       string
		catalog   func(*fakeCatalog)
		providers func(*fakeProviders)
		session   func(*fakeSessions)
		want      enum.ResultCode
		why       string
	}{
		{
			name: "invalid key before every lookup",
			key:  "short",
			catalog: func(c *fakeCatalog) {
				c.err = response.NewNotFoundException("product not found")
			},
			session: expired,
			want:    enum.CodeInvalidPayload,
			why:     "body and header validation run before any read",
		},
		{
			name: "unknown product before the session",
			catalog: func(c *fakeCatalog) {
				c.err = response.NewNotFoundException("product not found")
			},
			session: expired,
			want:    enum.CodeNotFound,
			why:     "the Product is read before the session is validated",
		},
		{
			name: "archived product before the session",
			catalog: func(c *fakeCatalog) {
				c.quote.ProductStatus = catalogEntity.ProductStatusArchived.String()
			},
			session: expired,
			want:    enum.CodeProductUnavailable,
			why:     "an archived Product is refused at the availability gate",
		},
		{
			name: "unapproved provider before the session",
			providers: func(p *fakeProviders) {
				p.err = response.NewProductUnavailableException("provider is not available")
			},
			session: expired,
			want:    enum.CodeProductUnavailable,
			why:     "the Provider gate runs before the session gate",
		},
		{
			name:    "expired session before the wallet",
			session: expired,
			want:    enum.CodeCaptiveSessionExpired,
			why:     "a broke customer with an expired session learns the session expired",
		},
		{
			name: "shortfall last",
			want: enum.CodeInsufficientBalance,
			why:  "the wallet is the only check inside the transaction",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h := newHarness(t)
			if tc.catalog != nil {
				tc.catalog(h.catalog)
			}
			if tc.providers != nil {
				tc.providers(h.providers)
			}
			if tc.session != nil {
				tc.session(h.sessions)
			}
			key := tc.key
			if key == "" {
				key = "checkout-key-1"
			}

			res, err := h.svc.Checkout(ctx, testAccount, key, h.checkoutRequest())
			assert.Nil(t, res)
			assertCode(t, err, tc.want)
			assert.Equal(t, int64(0), h.count(t, &entity.Order{}), tc.why)
			assert.Empty(t, h.entries(t, testAccount), "a refused checkout writes no ledger entry")
		})
	}
}

// API-ORDER-002's reason bound is the trimmed length: 200 characters plus padding is
// recorded, 201 is refused before the Order is even read.
func TestCancel_ReasonBoundAppliesToTheTrimmedValue(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	reason := strings.Repeat("r", 200)
	res, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{
		Reason: "  " + reason + "  ",
	})
	require.NoError(t, err)
	require.Len(t, res.Timeline, 2)
	assert.Equal(t, reason, res.Timeline[1].Note, "the note is the trimmed reason")

	res, err = h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{
		Reason: strings.Repeat("r", 201),
	})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeInvalidPayload)
}

// AC-ORDER-013: a paid, undispatched Order is canceled in full, with one refund
// entry and no Provider Balance entry.
func TestCancel_BeforeDispatchRefunds(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	res, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{Reason: "changed my mind"})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Refunded)
	assert.Equal(t, entity.OrderStatusCanceled.String(), res.Status)
	require.Len(t, res.Timeline, 2)
	assert.Equal(t, entity.OrderStatusCanceled.String(), res.Timeline[1].Status)
	assert.Equal(t, "changed my mind", res.Timeline[1].Note)

	balance, err := h.ledger.Balance(ctx, walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: testAccount,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(50000), balance, "the refund restores the balance")

	reversals := 0
	for _, entry := range h.entries(t, testAccount) {
		if entry.Kind == walletEntity.KindRefund {
			reversals++
			assert.Equal(t, int64(6500), entry.Amount)
		}
	}
	assert.Equal(t, 1, reversals)

	providerEntries, err := h.ledger.ListEntries(ctx, walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeProvider, ID: testProviderID,
	})
	require.NoError(t, err)
	assert.Empty(t, providerEntries, "a customer cancellation writes no Provider Balance entry")
}

// AC-ORDER-014: once the Order moved past paid, cancellation is CONFLICT and
// nothing changes.
func TestCancel_AfterDispatchConflicts(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")
	require.NoError(t, h.db.DB.Model(&entity.Order{}).
		Where("id = ?", order.ID).Update("status", entity.OrderStatusProvisioning).Error)

	res, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeConflict)

	stored, err := h.orders.GetByAccountAndID(ctx, testAccount, order.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.OrderStatusProvisioning, stored.Status)

	assert.Equal(t, int64(1), h.count(t, &entity.OrderEvent{}),
		"a refused cancel appends no timeline row")
	for _, entry := range h.entries(t, testAccount) {
		assert.NotEqual(t, walletEntity.KindRefund, entry.Kind, "a refused cancel writes no refund")
	}
}

// The repeat is a success that refunded nothing: the first cancel already returned
// the money, so the body says refunded: false and this call writes neither a refund
// entry nor a timeline row. Answering it with refunded: true, or writing the money
// again, turns this test red.
func TestCancel_IsIdempotent(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	first, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{Reason: "once"})
	require.NoError(t, err)
	second, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{Reason: "again"})
	require.NoError(t, err)
	assert.True(t, first.Refunded)
	assert.False(t, second.Refunded, "the repeat refunds nothing")
	assert.Equal(t, entity.OrderStatusCanceled.String(), second.Status)
	require.Len(t, second.Timeline, 2, "the repeat appends no second timeline row")

	refunds := 0
	for _, entry := range h.entries(t, testAccount) {
		if entry.Kind == walletEntity.KindRefund {
			refunds++
		}
	}
	assert.Equal(t, 1, refunds)
	assert.Equal(t, int64(2), h.count(t, &entity.OrderEvent{}), "paid and canceled, once each")
}

// staleReadRepo hands the service one Order as it was before a dispatch committed,
// then the real row. It is the window between the pre-transaction read and the
// conditional move, without needing a second connection.
type staleReadRepo struct {
	repository.OrderRepository
	stale  *entity.Order
	once   bool
	served bool
}

func (r *staleReadRepo) GetByAccountAndID(
	ctx context.Context, accountID, id uint,
) (*entity.Order, error) {
	if !r.once {
		r.once = true
		if r.stale != nil {
			r.served = true
			return r.stale, nil
		}
	}
	return r.OrderRepository.GetByAccountAndID(ctx, accountID, id)
}

// AC-ORDER-014: a cancel whose conditional move loses to a dispatch answers 409 from
// the row, writing nothing. The stale read is what lets the dispatch land between the
// service's read and its move — the race the conditional update exists for.
func TestCancel_LostRaceToDispatchConflicts(t *testing.T) {
	ctx := context.Background()
	reads := &staleReadRepo{}
	h := newHarnessWithOrders(t, func(inner repository.OrderRepository) repository.OrderRepository {
		reads.OrderRepository = inner
		return reads
	})
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	stale, err := h.orders.GetByAccountAndID(ctx, testAccount, order.ID)
	require.NoError(t, err)
	reads.stale = stale
	require.NoError(t, h.db.DB.Model(&entity.Order{}).
		Where("id = ?", order.ID).Update("status", entity.OrderStatusProvisioning).Error)

	res, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{})
	require.True(t, reads.served, "the stale read is what stages the window this test names")
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeConflict)

	for _, entry := range h.entries(t, testAccount) {
		assert.NotEqual(t, walletEntity.KindRefund, entry.Kind, "the loser refunds nothing")
	}
	assert.Equal(t, int64(1), h.count(t, &entity.OrderEvent{}), "the loser appends no timeline row")
}

// AC-ORDER-014's race half: a cancel that loses the conditional move to another
// cancel answers 200 from the stored row with refunded: false, and writes no second
// refund or timeline row. The stale read is what puts the two cancels in the window
// the conditional update guards: the service reads `paid`, the winner commits
// `canceled`, and this call's move then matches nothing.
func TestCancel_LostRaceAnswersFromStoredRow(t *testing.T) {
	ctx := context.Background()
	reads := &staleReadRepo{}
	h := newHarnessWithOrders(t, func(inner repository.OrderRepository) repository.OrderRepository {
		reads.OrderRepository = inner
		return reads
	})
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	stale, err := h.orders.GetByAccountAndID(ctx, testAccount, order.ID)
	require.NoError(t, err)
	reads.stale = stale

	// The winner commits first, outside the loser's transaction.
	at := time.Now().UTC()
	require.NoError(t, h.orders.CancelIfPaid(ctx, order.ID, testAccount, entity.OrderStatusPaid, at))
	require.NoError(t, h.orders.AppendEvent(ctx, &entity.OrderEvent{
		OrderID: order.ID, Status: entity.OrderStatusCanceled, Note: "canceled before dispatch", At: at,
	}))

	res, err := h.svc.Cancel(ctx, testAccount, order.ID, &dto.CancelRequest{})
	require.True(t, reads.served, "the stale read is what stages the window this test names")
	require.NoError(t, err)
	assert.False(t, res.Refunded, "the winner's refund is the only one")
	assert.Equal(t, entity.OrderStatusCanceled.String(), res.Status)
	require.Len(t, res.Timeline, 2, "the stored timeline is what the body reports")

	for _, entry := range h.entries(t, testAccount) {
		assert.NotEqual(t, walletEntity.KindRefund, entry.Kind, "the loser writes no refund")
	}
	assert.Equal(t, int64(2), h.count(t, &entity.OrderEvent{}), "no second timeline row")
}

// postCommitReadFailsRepo fails the scoped Order read once the cancel's conditional
// move has landed: a response assembled after the commit must not depend on a read
// that can fail, because the refund is already written.
type postCommitReadFailsRepo struct {
	repository.OrderRepository
	armed bool
}

func (r *postCommitReadFailsRepo) CancelIfPaid(
	ctx context.Context, orderID, accountID uint, from entity.OrderStatus, at time.Time,
) error {
	if err := r.OrderRepository.CancelIfPaid(ctx, orderID, accountID, from, at); err != nil {
		return err
	}
	r.armed = true
	return nil
}

func (r *postCommitReadFailsRepo) GetByAccountAndID(
	ctx context.Context, accountID, id uint,
) (*entity.Order, error) {
	if r.armed {
		return nil, errors.New("order read failed after the cancel committed")
	}
	return r.OrderRepository.GetByAccountAndID(ctx, accountID, id)
}

// AC-ORDER-013's response half: a cancel that has committed answers from what its
// own transaction wrote. Re-reading the Order afterwards could turn a refund that
// already happened into a 404 or 500.
func TestCancel_AnswersFromCommittedFacts(t *testing.T) {
	ctx := context.Background()
	race := &postCommitReadFailsRepo{}
	h := newHarnessWithOrders(t, func(inner repository.OrderRepository) repository.OrderRepository {
		race.OrderRepository = inner
		return race
	})
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	res, err := h.svc.Cancel(ctx, testAccount, order.ID,
		&dto.CancelRequest{Reason: "changed my mind"})
	require.NoError(t, err)
	assert.True(t, res.Refunded)
	assert.Equal(t, entity.OrderStatusCanceled.String(), res.Status)
	require.Len(t, res.Timeline, 2, "the committed timeline is in the body")
	assert.Equal(t, "changed my mind", res.Timeline[1].Note)

	balance, err := h.ledger.Balance(ctx, walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: testAccount,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(50000), balance, "the refund is committed whatever the read would have said")
}

func TestCancel_ForeignAccountIsNotFound(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "cancel-key-1")

	res, err := h.svc.Cancel(ctx, testOtherAccount, order.ID, &dto.CancelRequest{})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeNotFound)

	stored, err := h.orders.GetByAccountAndID(ctx, testAccount, order.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.OrderStatusPaid, stored.Status)
	for _, entry := range h.entries(t, testAccount) {
		assert.NotEqual(t, walletEntity.KindRefund, entry.Kind)
	}
}
