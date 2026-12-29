package service_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	catalogDto "vibe-ddd-golang/internal/application/catalog/dto"
	catalogEntity "vibe-ddd-golang/internal/application/catalog/entity"
	orderDto "vibe-ddd-golang/internal/application/order/dto"
	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	orderRepo "vibe-ddd-golang/internal/application/order/repository"
	orderService "vibe-ddd-golang/internal/application/order/service"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepo "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/application/provisioning/dto"
	provisioningEntity "vibe-ddd-golang/internal/application/provisioning/entity"
	credRepo "vibe-ddd-golang/internal/application/provisioning/repository"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	storeRepo "vibe-ddd-golang/internal/application/store/repository"
	storeService "vibe-ddd-golang/internal/application/store/service"
	userRepo "vibe-ddd-golang/internal/application/user/repository"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	walletRepo "vibe-ddd-golang/internal/application/wallet/repository"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/pkg/secretbox"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const (
	testAccount    = uint(5)
	testProviderID = uint(7)
	testProductID  = uint(12)
	testSessionID  = "cs_01J8Z8Q3"
	testToken      = "pull-token-0123456789"
	testMAC        = "aa:bb:cc:dd:ee:ff"
	testKey        = "test-credential-key-with-enough-length"
	testEndpoint   = "https://provider.test"
	testPrint      = "aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899"
)

// stubProviders is the provider seam: a table of adapter configs by id and by
// pull token, so a test can change the Provider's kind without a database.
type stubProviders struct {
	mu      sync.Mutex
	configs map[uint]*provisioningService.ProviderConfig
	tokens  map[string]*provisioningService.ProviderConfig
}

func (p *stubProviders) ProvisioningConfig(
	_ context.Context, providerID uint,
) (*provisioningService.ProviderConfig, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if cfg, ok := p.configs[providerID]; ok {
		return cfg, nil
	}
	return nil, response.NewProductUnavailableException("provider is not available")
}

func (p *stubProviders) ProvisioningByToken(
	_ context.Context, token string,
) (*provisioningService.ProviderConfig, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if cfg, ok := p.tokens[token]; ok {
		return cfg, nil
	}
	return nil, response.NewUnauthorizedException("invalid provisioning token")
}

func (p *stubProviders) setKind(kind providerEntity.AdapterKind) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.configs[testProviderID].AdapterKind = kind
	p.tokens[testToken].AdapterKind = kind
}

// scriptedAdapter records every dispatch and answers through its hook. It is
// the Adapter port's test implementation, not a fake of the provisioning
// service, so the tests exercise the real selection and retry rules.
type scriptedAdapter struct {
	mu    sync.Mutex
	hook  func(*provisioningService.DispatchInput) (*provisioningService.DispatchResult, error)
	calls []provisioningService.DispatchInput
}

func (a *scriptedAdapter) Dispatch(
	_ context.Context, input *provisioningService.DispatchInput,
) (*provisioningService.DispatchResult, error) {
	a.mu.Lock()
	a.calls = append(a.calls, *input)
	hook := a.hook
	a.mu.Unlock()
	if hook != nil {
		return hook(input)
	}
	return &provisioningService.DispatchResult{
		Kind: provisioningService.OutcomeAwaiting,
	}, nil
}

func (a *scriptedAdapter) answer(kind provisioningService.OutcomeKind, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hook = func(*provisioningService.DispatchInput) (*provisioningService.DispatchResult, error) {
		return &provisioningService.DispatchResult{Kind: kind, Reason: reason}, nil
	}
}

func (a *scriptedAdapter) fail(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hook = func(*provisioningService.DispatchInput) (*provisioningService.DispatchResult, error) {
		return nil, err
	}
}

func (a *scriptedAdapter) recorded() []provisioningService.DispatchInput {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]provisioningService.DispatchInput(nil), a.calls...)
}

// stubCatalog answers the price quote checkout snapshots and renders.
type stubCatalog struct {
	quote *catalogDto.PriceQuote
	err   error
}

func (c *stubCatalog) Price(context.Context, uint) (*catalogDto.PriceQuote, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.quote, nil
}

type stubSellable struct{ err error }

func (s stubSellable) Sellable(context.Context, uint) error { return s.err }

func (s stubSellable) MemberProviderID(context.Context, uint) (uint, error) {
	return testProviderID, nil
}

type stubSessions struct {
	mac string
	err error
}

func (s stubSessions) RequireLiveForCheckout(
	context.Context, string, uint,
) (*orderService.SessionFacts, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &orderService.SessionFacts{ClientMAC: s.mac}, nil
}

type harness struct {
	t         *testing.T
	db        *database.Database
	cfg       *config.Config
	logger    *zap.Logger
	box       *secretbox.Box
	orders    orderRepo.OrderRepository
	ledger    walletRepo.LedgerRepository
	wallet    walletService.WalletService
	creds     credRepo.CredentialRepository
	storeRepo storeRepo.CaptiveSessionRepository
	catalog   *stubCatalog
	providers *stubProviders
	adapter   *scriptedAdapter
	prov      provisioningService.ProvisioningService
	orderSvc  orderService.OrderService
	gateway   storeService.OrderGateway
	store     storeService.StoreService

	keyCounter atomic.Int64
}

func newHarness(t *testing.T) *harness {
	return newHarnessWith(t, nil)
}

// newHarnessWith lets a test replace the logger, which is how the no-secrets
// proof observes what the services actually logged (AC-ORDER-020).
func newHarnessWith(t *testing.T, logger *zap.Logger) *harness {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	if logger == nil {
		logger = testutil.NewSilentLogger()
	}
	cfg := &config.Config{}
	cfg.App.Environment = "development"
	cfg.Marketplace.CredentialKey = testKey
	cfg.Marketplace.CaptiveSessionTTL = 30 * time.Minute
	cfg.Marketplace.RebindBudget = 2
	cfg.Marketplace.ProvisioningRetryWindow = 24 * time.Hour
	cfg.Marketplace.ProvisioningRetryInterval = 30 * time.Second

	box, err := secretbox.New(cfg.Marketplace.CredentialKey)
	require.NoError(t, err)

	p := params.Params{MainDB: db}
	orders := orderRepo.NewOrderRepository(p, logger)
	users := userRepo.NewUserRepository(p, logger)
	ledger := walletRepo.NewLedgerRepository(p, logger)
	wallets := walletService.NewWalletService(ledger, nil, nil, nil, nil, db, cfg, logger)
	creds := credRepo.NewCredentialRepository(p, logger)
	storeSessions := storeRepo.NewCaptiveSessionRepository(p, logger)
	providersRepo := providerRepo.NewProviderRepository(p, logger)

	catalog := &stubCatalog{quote: defaultQuote()}
	adapter := &scriptedAdapter{}
	providerSeam := &stubProviders{
		configs: map[uint]*provisioningService.ProviderConfig{
			testProviderID: providerConfig(providerEntity.AdapterKindGRPC),
		},
		tokens: map[string]*provisioningService.ProviderConfig{
			testToken: providerConfig(providerEntity.AdapterKindGRPC),
		},
	}

	sink := orderService.NewResultSink(
		orders, orderService.NewWalletGateway(wallets), db, logger)
	prov := provisioningService.NewProvisioningService(
		creds, providerSeam,
		provisioningService.AdapterSet{
			GRPC: adapter,
			Pull: provisioningService.NewPullAdapter(),
		},
		box, sink, cfg, db, logger)
	gateway := orderService.NewProvisioningGateway(prov)
	orderSvc := orderService.NewOrderService(
		orders, orderService.NewWalletGateway(wallets), catalog,
		stubSellable{}, stubSessions{mac: testMAC}, gateway,
		orderService.NewAccountGateway(users), cfg, db, logger)
	orderGateway := orderService.NewStoreOrderGateway(orders, catalog, gateway)
	store := storeService.NewStoreService(
		storeSessions, storeService.NewProviderLookup(providersRepo), orderGateway, cfg,
		db, logger)

	return &harness{
		t: t, db: db, cfg: cfg, logger: logger, box: box,
		orders: orders, ledger: ledger, wallet: wallets, creds: creds,
		storeRepo: storeSessions, catalog: catalog, providers: providerSeam,
		adapter: adapter, prov: prov, orderSvc: orderSvc,
		gateway: orderGateway, store: store,
	}
}

func providerConfig(kind providerEntity.AdapterKind) *provisioningService.ProviderConfig {
	print := testPrint
	return &provisioningService.ProviderConfig{
		ProviderID:  testProviderID,
		ProviderKey: "kopi-net",
		AdapterKind: kind,
		Endpoint:    testEndpoint,
		Fingerprint: &print,
	}
}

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
		ProfileRef:    "10mbps",
		ProviderKey:   "kopi-net",
		ProviderName:  "Kopi Net",
	}
}

// credit funds the Wallet through the ledger, the way a paid Top-Up would.
func (h *harness) credit(amount int64) {
	h.t.Helper()
	require.NoError(h.t, h.ledger.Create(context.Background(), &walletEntity.LedgerEntry{
		OwnerType:     walletEntity.OwnerTypeAccount,
		OwnerID:       testAccount,
		Kind:          walletEntity.KindTopUp,
		Amount:        amount,
		Currency:      walletEntity.CurrencyIDR,
		ReferenceType: walletEntity.ReferenceTypeTopUp,
		ReferenceID:   1,
	}))
}

func (h *harness) checkout(sessionID string) (*orderService.CheckoutResult, error) {
	key := fmt.Sprintf("key-%08d", h.keyCounter.Add(1))
	return h.orderSvc.Checkout(context.Background(), testAccount, key, &orderDto.CheckoutRequest{
		ProductID:        testProductID,
		CaptiveSessionID: sessionID,
	})
}

func (h *harness) mustCheckout(sessionID string) *orderService.CheckoutResult {
	h.t.Helper()
	res, err := h.checkout(sessionID)
	require.NoError(h.t, err)
	return res
}

func (h *harness) credential(orderID uint) *provisioningEntity.Credential {
	h.t.Helper()
	credential, err := h.creds.GetByOrderID(context.Background(), orderID)
	require.NoError(h.t, err)
	return credential
}

func (h *harness) credentialCount() int64 {
	h.t.Helper()
	var count int64
	require.NoError(h.t, h.db.Model(&provisioningEntity.Credential{}).Count(&count).Error)
	return count
}

func (h *harness) order(orderID uint) *orderEntity.Order {
	h.t.Helper()
	order, err := h.orders.GetByID(context.Background(), orderID)
	require.NoError(h.t, err)
	return order
}

func (h *harness) refundCount(orderID uint) int64 {
	h.t.Helper()
	var count int64
	require.NoError(h.t, h.db.Model(&walletEntity.LedgerEntry{}).
		Where("reference_type = ? AND reference_id = ? AND kind = ?",
			walletEntity.ReferenceTypeOrder, orderID, walletEntity.KindRefund).
		Count(&count).Error)
	return count
}

func (h *harness) setKind(kind providerEntity.AdapterKind) {
	h.providers.setKind(kind)
}

// seedCredential stores a credential with a known plaintext, so golden documents
// are stable and do not depend on a random password.
func (h *harness) seedCredential(
	orderID uint, username, password, profile, mac string, acknowledged bool,
) *provisioningEntity.Credential {
	h.t.Helper()
	sealed, err := h.box.Seal(password, fmt.Sprint(orderID))
	require.NoError(h.t, err)
	credential := &provisioningEntity.Credential{
		OrderID:            orderID,
		ProviderID:         testProviderID,
		Username:           username,
		PasswordCiphertext: sealed,
		ProfileRef:         profile,
		BoundMAC:           mac,
		CreatedAt:          h.now(),
		UpdatedAt:          h.now(),
	}
	if acknowledged {
		at := h.now()
		credential.AcknowledgedAt = &at
	}
	require.NoError(h.t, h.creds.Create(context.Background(), credential))
	return credential
}

func (h *harness) acknowledge(
	items ...dto.AcknowledgeItem,
) (*dto.AcknowledgeResponse, error) {
	return h.prov.Acknowledge(context.Background(), testToken,
		&dto.AcknowledgeRequest{Items: items})
}

func (h *harness) pullScript(format string) (*dto.PullDocument, error) {
	return h.prov.PullScript(context.Background(), testToken, format)
}

// now is the one clock the harness uses for stored rows, so SQLite's text
// comparisons never mix offsets.
func (h *harness) now() time.Time { return time.Now().UTC() }

func (h *harness) seedSession(id string) {
	h.t.Helper()
	require.NoError(h.t, h.storeRepo.Create(context.Background(), &storeEntity.CaptiveSession{
		ID:            id,
		ProviderID:    testProviderID,
		PortalRuntime: "browser",
		UserAgent:     "test",
		ClientMAC:     testMAC,
		ClientIP:      "10.0.0.1",
		ExpiresAt:     time.Now().Add(time.Hour),
	}))
}
