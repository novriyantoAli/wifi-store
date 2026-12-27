package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/application/store/dto"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	"vibe-ddd-golang/internal/application/store/repository"
	"vibe-ddd-golang/internal/application/store/service"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// browserUserAgent is a real browser: the only runtime that may hand off to
	// the companion app (ADR 0003).
	browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	// sheetUserAgent is the iOS Captive Network Assistant: it claims Safari and
	// still is not a browser, which is what makes it the interesting case.
	sheetUserAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) " +
		"AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 " +
		"CaptiveNetworkSupport-357.1.1 wispr"
)

// fakeOrders is the order.Module side of store's port. The default answers "no
// Order", which is the T-006 state every existing test expects.
type fakeOrders struct {
	views     map[string]*service.OrderView
	rebound   []string
	delivered []string
	err       error
}

func (f *fakeOrders) ViewForSession(
	_ context.Context, sessionID string,
) (*service.OrderView, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.views[sessionID], nil
}

func (f *fakeOrders) BindCredential(
	_ context.Context, sessionID, mac string,
) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	f.rebound = append(f.rebound, sessionID+"|"+mac)
	return true, nil
}

func (f *fakeOrders) DeliverCredential(_ context.Context, sessionID string) error {
	f.delivered = append(f.delivered, sessionID)
	return nil
}

type harness struct {
	svc       service.StoreService
	sessions  repository.CaptiveSessionRepository
	providers providerRepository.ProviderRepository
	db        *database.Database
	cfg       *config.Config
	ownerID   uint
	orders    *fakeOrders
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	logger := testutil.NewSilentLogger()
	sessions := repository.NewCaptiveSessionRepository(params.Params{MainDB: db}, logger)
	providers := providerRepository.NewProviderRepository(params.Params{MainDB: db}, logger)

	cfg := &config.Config{}
	cfg.Marketplace.CaptiveSessionTTL = 30 * time.Minute
	cfg.Marketplace.RebindBudget = 2

	orders := &fakeOrders{views: map[string]*service.OrderView{}}

	return &harness{
		svc: service.NewStoreService(
			sessions, service.NewProviderLookup(providers), orders, cfg, db, logger),
		orders:    orders,
		sessions:  sessions,
		providers: providers,
		db:        db,
		cfg:       cfg,
	}
}

// seedProvider stores an approved Provider: the marketplace's normal state for a
// Storefront a portal is pointing at.
func (h *harness) seedProvider(t *testing.T, key, name string) *providerEntity.Provider {
	t.Helper()
	// providers.owner_user_id is unique among non-rejected Providers, so each
	// seeded Provider gets its own applicant Account.
	h.ownerID++
	provider := testutil.CreateProviderFixture(key, name, h.ownerID)
	require.NoError(t, h.providers.Create(context.Background(), provider))
	provider.Status = providerEntity.ProviderStatusApproved
	require.NoError(t, h.providers.Decide(
		context.Background(), provider, providerEntity.ProviderStatusPending))
	return provider
}

func (h *harness) open(
	t *testing.T, providerKey, mac, ip, userAgent string,
) *dto.SessionCreatedResponse {
	t.Helper()
	res, err := h.svc.OpenSession(context.Background(), &dto.OpenSessionRequest{
		ProviderKey: providerKey,
		Client:      dto.ClientAddress{MAC: mac, IP: ip},
	}, userAgent)
	require.NoError(t, err)
	return res
}

// openBrowser opens a session the way the happy path does: a real browser on a
// device that has not re-bound yet.
func (h *harness) openBrowser(t *testing.T, providerKey string) *dto.SessionCreatedResponse {
	t.Helper()
	return h.open(t, providerKey, "aa:bb:cc:dd:ee:ff", "10.10.0.5", browserUserAgent)
}

// seedExpiredSession stores a session whose lifetime already passed. It is written
// through the repository rather than opened through the service because the service
// mints expires_at from the clock, and the test needs the past.
func (h *harness) seedExpiredSession(t *testing.T, providerID uint) *storeEntity.CaptiveSession {
	t.Helper()
	session := &storeEntity.CaptiveSession{
		ID:            "cs_expired000000000001",
		ProviderID:    providerID,
		PortalRuntime: "browser",
		UserAgent:     browserUserAgent,
		ClientMAC:     "aa:bb:cc:dd:ee:ff",
		ClientIP:      "10.10.0.5",
		ExpiresAt:     time.Now().Add(-time.Minute),
	}
	require.NoError(t, h.sessions.Create(context.Background(), session))
	return session
}

func (h *harness) stored(t *testing.T, id string) *storeEntity.CaptiveSession {
	t.Helper()
	session, err := h.sessions.GetByID(context.Background(), id)
	require.NoError(t, err)
	return session
}

func (h *harness) ledgerCount(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, h.db.Model(&walletEntity.LedgerEntry{}).Count(&count).Error)
	return count
}

func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok, "expected an AppError, got %T", err)
	assert.Equal(t, code, ae.Code)
}

// TestCaptiveSession_Create is AC-STORE-005 and AC-STORE-006's creation half: a
// plain browser opens a session with the four contract fields, the runtime is
// classified from the header, and the row stores what the response withholds.
func TestCaptiveSession_Create(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")

	before := time.Now()
	res := h.open(t, provider.Key, "AA:BB:CC:DD:EE:FF", "10.10.0.5", browserUserAgent)

	assert.True(t, strings.HasPrefix(res.SessionID, "cs_"),
		"the session id is opaque and carries its resource prefix: %q", res.SessionID)
	assert.Equal(t, "browser", res.PortalRuntime)
	assert.True(t, res.HandoffAllowed)
	assert.WithinDuration(t, before.Add(30*time.Minute), res.ExpiresAt, time.Minute,
		"the configured lifetime is the default 30 minutes")

	stored := h.stored(t, res.SessionID)
	assert.Equal(t, provider.ID, stored.ProviderID)
	assert.Equal(t, browserUserAgent, stored.UserAgent)
	// The MAC is normalized, so a later re-bind compares one canonical form.
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", stored.ClientMAC)
	assert.Equal(t, "10.10.0.5", stored.ClientIP)
	assert.Zero(t, stored.Rebinds)
}

// An unknown key and a key outside the published window answer the same NOT_FOUND:
// the window cannot name a Provider, and saying which shape is valid would confirm
// the wrong thing (API-STORE-002's failure table has no 400 for the key).
func TestCaptiveSession_UnknownProviderNotFound(t *testing.T) {
	h := newHarness(t)

	for _, key := range []string{"missing-provider", "NOT_A_KEY", "abc"} {
		_, err := h.svc.OpenSession(context.Background(), &dto.OpenSessionRequest{
			ProviderKey: key,
			Client:      dto.ClientAddress{MAC: "aa:bb:cc:dd:ee:ff", IP: "10.10.0.5"},
		}, browserUserAgent)
		assertCode(t, err, enum.CodeNotFound)
	}
}

func TestCaptiveSession_InvalidClientRejected(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")

	for name, client := range map[string]dto.ClientAddress{
		"bad mac": {MAC: "not-a-mac", IP: "10.10.0.5"},
		"bad ip":  {MAC: "aa:bb:cc:dd:ee:ff", IP: "10.10.0.500"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.svc.OpenSession(context.Background(), &dto.OpenSessionRequest{
				ProviderKey: provider.Key,
				Client:      client,
			}, browserUserAgent)
			assertCode(t, err, enum.CodeInvalidPayload)
		})
	}

	var count int64
	require.NoError(t, h.db.Model(&storeEntity.CaptiveSession{}).Count(&count).Error)
	assert.Zero(t, count, "a refused client address stores no session")
}

// AC-STORE-006's other half: a body that claims a runtime is still classified by
// its User-Agent. The DTO has no field for it, so the value is dropped at the
// transport and cannot reach the row.
func TestCaptiveSession_RuntimeIsNeverFromTheBody(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")

	// The portal is driven by whatever a router template sends; this body is the
	// shape a page that wanted to be a browser would post.
	body := `{"provider_key":"` + provider.Key + `","portal_runtime":"browser",` +
		`"client":{"mac":"aa:bb:cc:dd:ee:ff","ip":"10.10.0.5"}}`
	var req dto.OpenSessionRequest
	require.NoError(t, json.Unmarshal([]byte(body), &req))

	res, err := h.svc.OpenSession(context.Background(), &req, sheetUserAgent)
	require.NoError(t, err)
	assert.Equal(t, "captive_assistant", res.PortalRuntime)
	assert.False(t, res.HandoffAllowed, "a captive sheet may not offer the app")
	assert.Equal(t, "captive_assistant", h.stored(t, res.SessionID).PortalRuntime.String())
}

// AC-STORE-009: the captured address and the raw User-Agent are stored, and never
// rendered. The check runs over the serialized body rather than the struct, so a
// field added later with a JSON tag of its own is caught too.
func TestCaptiveSession_DoesNotEchoClientValues(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	mac, ip := "de:ad:be:ef:00:11", "192.168.88.24"

	res := h.open(t, provider.Key, mac, ip, sheetUserAgent)
	status, err := h.svc.SessionStatus(context.Background(), res.SessionID)
	require.NoError(t, err)

	for name, body := range map[string]any{"create": res, "status": status} {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		text := strings.ToLower(string(encoded))
		assert.NotContains(t, text, mac, "%s echoes the client MAC", name)
		assert.NotContains(t, text, ip, "%s echoes the client IP", name)
		assert.NotContains(t, text, "captivenetworksupport", "%s echoes the User-Agent", name)
		for _, key := range []string{`"client"`, `"mac"`, `"ip"`, `"user_agent"`} {
			assert.NotContains(t, text, key, "%s renders a private field %s", name, key)
		}
	}
}

// AC-STORE-007's refusal half, proved where the guard lives. The criterion asks for
// two things a checkout does — `410 CAPTIVE_SESSION_EXPIRED` on an expired session,
// and no debit — but only the first is reachable from this package: no ledger
// writer exists here until `order.Checkout` lands in T-007, so a `ledger_entries`
// count of zero would be vacuous rather than evidence. What this test does prove,
// falsifiably, is that the guard refuses without writing: the row is byte-identical
// afterwards. T-007 owns the debit half, exactly as `tasks.md` splits AC-WALLET-003's
// checkout half away from T-004.
func TestCaptiveSession_ExpiredRejectsCheckout(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	session := h.seedExpiredSession(t, provider.ID)

	_, err := h.svc.RequireLiveForCheckout(context.Background(), session.ID, provider.ID)
	assertCode(t, err, enum.CodeCaptiveSessionExpired)

	stored := h.stored(t, session.ID)
	assert.Equal(t, session.ClientMAC, stored.ClientMAC)
	assert.Equal(t, session.ClientIP, stored.ClientIP)
	assert.Zero(t, stored.Rebinds)
	assert.True(t, session.ExpiresAt.Equal(stored.ExpiresAt))
	assert.True(t, session.UpdatedAt.Equal(stored.UpdatedAt),
		"a refused checkout writes nothing, not even a timestamp")
}

// Design checkout step 3: "reject when expired or owned by another Provider".
// A session opened at one Storefront must not carry a checkout at another, or a
// credential would be issued onto a router the customer never paid for. The
// refusal is NOT_FOUND, matching how the contract answers a Product that belongs
// to another Provider, so a foreign session id is not confirmed to exist.
func TestCaptiveSession_CheckoutRejectsAnotherProvidersSession(t *testing.T) {
	h := newHarness(t)
	mine := h.seedProvider(t, "kopinet-harian", "Kopinet")
	other := h.seedProvider(t, "kopinet-malam", "Kopinet Malam")
	session := h.openBrowser(t, other.Key)

	_, err := h.svc.RequireLiveForCheckout(context.Background(), session.SessionID, mine.ID)
	assertCode(t, err, enum.CodeNotFound)

	// The same session passes for the Provider that opened it: the rule is the
	// ownership comparison, not a blanket refusal.
	live, err := h.svc.RequireLiveForCheckout(context.Background(), session.SessionID, other.ID)
	require.NoError(t, err)
	assert.Equal(t, other.ID, live.ProviderID)
}

// AC-STORE-008: the budget is spent by successful re-binds only, and the third
// change is CONFLICT with the stored address left where the second put it.
func TestRebind_BudgetExhausted(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	session := h.openBrowser(t, provider.Key)

	res, err := h.svc.Rebind(ctx, session.SessionID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:66", IP: "10.10.0.9"},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, res.RebindsRemaining)

	res, err = h.svc.Rebind(ctx, session.SessionID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:77", IP: "10.10.0.10"},
	})
	require.NoError(t, err)
	assert.Zero(t, res.RebindsRemaining)

	_, err = h.svc.Rebind(ctx, session.SessionID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:88", IP: "10.10.0.11"},
	})
	assertCode(t, err, enum.CodeConflict)

	stored := h.stored(t, session.SessionID)
	assert.Equal(t, 2, stored.Rebinds)
	assert.Equal(t, "11:22:33:44:55:77", stored.ClientMAC)
	assert.Equal(t, "10.10.0.10", stored.ClientIP)
}

// API-STORE-004's idempotency note: re-posting the device's current address costs
// nothing, so a page that retries a successful call does not lock the customer out.
func TestRebind_SameClientKeepsBudget(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	session := h.openBrowser(t, provider.Key)

	res, err := h.svc.Rebind(context.Background(), session.SessionID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "AA:BB:CC:DD:EE:FF", IP: "10.10.0.5"},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, res.RebindsRemaining)

	stored := h.stored(t, session.SessionID)
	assert.Zero(t, stored.Rebinds)
}

func TestRebind_ExpiredSessionGone(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	session := h.seedExpiredSession(t, provider.ID)

	_, err := h.svc.Rebind(context.Background(), session.ID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:66", IP: "10.10.0.9"},
	})
	assertCode(t, err, enum.CodeCaptiveSessionExpired)
}

func TestRebind_UnknownSessionNotFound(t *testing.T) {
	h := newHarness(t)

	_, err := h.svc.Rebind(context.Background(), "cs_missing", &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:66", IP: "10.10.0.9"},
	})
	assertCode(t, err, enum.CodeNotFound)
}

// The "session live, no Order" row of API-STORE-003 is `"order": null`. Emitting
// the key at all matters: a client polling for an Order must be able to tell "none
// yet" from "this server does not report Orders".
func TestSessionStatus_NoOrderIsNull(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	created := h.openBrowser(t, provider.Key)

	res, err := h.svc.SessionStatus(context.Background(), created.SessionID)
	require.NoError(t, err)
	assert.Equal(t, created.SessionID, res.SessionID)
	assert.Equal(t, "browser", res.PortalRuntime)
	assert.True(t, res.HandoffAllowed)

	encoded, err := json.Marshal(res)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"order":null`)
}

func TestSessionStatus_UnknownSessionNotFound(t *testing.T) {
	h := newHarness(t)

	_, err := h.svc.SessionStatus(context.Background(), "cs_missing")
	assertCode(t, err, enum.CodeNotFound)
}

func TestSessionStatus_ExpiredGone(t *testing.T) {
	h := newHarness(t)
	provider := h.seedProvider(t, "kopinet-harian", "Kopinet")
	session := h.seedExpiredSession(t, provider.ID)

	_, err := h.svc.SessionStatus(context.Background(), session.ID)
	assertCode(t, err, enum.CodeCaptiveSessionExpired)
}

// API-STORE-003: the store maps the order domain's view into the public body,
// including the credential the gateway released, and renders no Provider-private
// field.
func TestSessionStatus_ProjectsTheOrderAndCredential(t *testing.T) {
	h := newHarness(t)
	h.seedProvider(t, "kopi-net", "Kopi Net")
	created := h.openBrowser(t, "kopi-net")
	h.orders.views[created.SessionID] = &service.OrderView{
		ID:           42,
		Status:       "active",
		ProductID:    12,
		ProductName:  "Harian 10 Mbps",
		ProviderKey:  "kopi-net",
		ProviderName: "Kopi Net",
		Credential:   &service.CredentialView{Username: "hs_alpha", Password: "pass-alpha"},
	}

	res, err := h.svc.SessionStatus(context.Background(), created.SessionID)
	require.NoError(t, err)
	require.NotNil(t, res.Order)
	assert.Equal(t, uint(42), res.Order.ID)
	assert.Equal(t, "active", res.Order.Status)
	assert.Equal(t, "Harian 10 Mbps", res.Order.Product.Name)
	require.NotNil(t, res.Order.Credential)
	assert.Equal(t, "hs_alpha", res.Order.Credential.Username)
	assert.Equal(t, "pass-alpha", res.Order.Credential.Password)
}

// API-STORE-003 / AC-ORDER-017: a view without a credential renders none, which
// is the store's half of "no password before active".
func TestSessionStatus_OrderWithoutCredentialRendersNone(t *testing.T) {
	h := newHarness(t)
	h.seedProvider(t, "kopi-net", "Kopi Net")
	created := h.openBrowser(t, "kopi-net")
	h.orders.views[created.SessionID] = &service.OrderView{
		ID: 42, Status: "provisioning", ProductID: 12, ProductName: "Harian 10 Mbps",
		ProviderKey: "kopi-net", ProviderName: "Kopi Net",
	}

	res, err := h.svc.SessionStatus(context.Background(), created.SessionID)
	require.NoError(t, err)
	require.NotNil(t, res.Order)
	assert.Equal(t, "provisioning", res.Order.Status)
	assert.Nil(t, res.Order.Credential)
}

// API-STORE-004: the re-bind asks the order domain for the credential update in
// the same call the budget is spent.
func TestRebind_RecordsTheNewCredentialBinding(t *testing.T) {
	h := newHarness(t)
	h.seedProvider(t, "kopi-net", "Kopi Net")
	created := h.openBrowser(t, "kopi-net")

	res, err := h.svc.Rebind(context.Background(), created.SessionID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:66", IP: "10.10.0.9"},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, res.RebindsRemaining)
	require.Len(t, h.orders.rebound, 1)
	assert.Equal(t, created.SessionID+"|11:22:33:44:55:66", h.orders.rebound[0])
	require.Len(t, h.orders.delivered, 1)
	assert.Equal(t, created.SessionID, h.orders.delivered[0])
}

// API-STORE-004: the binding write and the budget share a transaction, so a
// credential failure leaves the session on its previous address and spends no
// re-bind.
func TestRebind_CredentialFailureRollsBackTheBudget(t *testing.T) {
	h := newHarness(t)
	h.seedProvider(t, "kopi-net", "Kopi Net")
	created := h.openBrowser(t, "kopi-net")
	h.orders.err = response.NewInternalServerException("credential update failed")

	_, err := h.svc.Rebind(context.Background(), created.SessionID, &dto.RebindRequest{
		Client: dto.ClientAddress{MAC: "11:22:33:44:55:66", IP: "10.10.0.9"},
	})
	require.Error(t, err)

	stored, readErr := h.sessions.GetByID(context.Background(), created.SessionID)
	require.NoError(t, readErr)
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", stored.ClientMAC)
	assert.Equal(t, 0, stored.Rebinds)
}
