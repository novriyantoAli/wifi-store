package service_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/tripay"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testTripayKey = "tripay-private-key-for-wallet-tests"

type fakeTripay struct {
	calls    int
	lastReq  tripay.CreateRequest
	fail     error
	verifier tripay.Client
}

func (f *fakeTripay) CreateClosedTransaction(
	_ context.Context, req tripay.CreateRequest,
) (*tripay.Transaction, error) {
	f.calls++
	f.lastReq = req
	if f.fail != nil {
		return nil, f.fail
	}
	return &tripay.Transaction{
		Reference:   "gw-" + req.MerchantRef,
		MerchantRef: req.MerchantRef,
		QRString:    "00020101021126" + req.MerchantRef,
		Amount:      req.Amount,
		Status:      "UNPAID",
	}, nil
}

func (f *fakeTripay) VerifyCallbackSignature(body []byte, signature string) bool {
	if f.verifier == nil {
		f.verifier = tripay.NewClient(tripay.Config{PrivateKey: testTripayKey})
	}
	return f.verifier.VerifyCallbackSignature(body, signature)
}

type stubAccounts struct {
	existing map[uint]bool
}

func (s stubAccounts) Account(
	_ context.Context, accountID uint,
) (*service.AccountProfile, bool, error) {
	if !s.existing[accountID] {
		return nil, false, nil
	}
	return &service.AccountProfile{
		Name:  "Test Customer",
		Email: "customer@example.com",
		Phone: "+628123456789",
	}, true, nil
}

type moneyHarness struct {
	db          *database.Database
	svc         service.WalletService
	ledger      repository.LedgerRepository
	topups      repository.TopUpRepository
	adjustments repository.AdjustmentRepository
	gateway     *fakeTripay
	cfg         *config.Config
}

func newMoneyHarness(t *testing.T, accounts ...uint) *moneyHarness {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	cfg := &config.Config{}
	cfg.Marketplace.TopUpTTL = 15 * time.Minute
	cfg.Marketplace.TopUpMinAmount = 5000
	cfg.Marketplace.TopUpMaxAmount = 2_000_000
	cfg.Marketplace.AdjustmentCap = 250_000

	logger := testutil.NewSilentLogger()
	ledger := repository.NewLedgerRepository(params.Params{MainDB: db}, logger)
	topups := repository.NewTopUpRepository(params.Params{MainDB: db}, logger)
	adjustments := repository.NewAdjustmentRepository(params.Params{MainDB: db}, logger)
	gateway := &fakeTripay{}
	existing := make(map[uint]bool, len(accounts))
	for _, id := range accounts {
		existing[id] = true
	}
	svc := service.NewWalletService(
		ledger, topups, adjustments, gateway, stubAccounts{existing: existing}, db, cfg, logger)
	return &moneyHarness{
		db: db, svc: svc, ledger: ledger, topups: topups, adjustments: adjustments,
		gateway: gateway, cfg: cfg,
	}
}

func callbackBody(
	t *testing.T, reference, merchantRef, status string, totalAmount int64, paidAt string,
) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"reference":    reference,
		"merchant_ref": merchantRef,
		"status":       status,
		"total_amount": totalAmount,
		"paid_at":      paidAt,
	})
	require.NoError(t, err)
	return raw
}

func signCallback(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testTripayKey))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func accountBalance(t *testing.T, ledger repository.LedgerRepository, accountID uint) int64 {
	t.Helper()
	balance, err := ledger.Balance(context.Background(), entity.AccountOwner(accountID))
	require.NoError(t, err)
	return balance
}

// AC-WALLET-005: a Top-Up in bounds returns a reference, the amount, a locally
// renderable QR string, and expires_at with no redirect URL; reading it back is
// scoped to the owning Account. No Wallet entry exists until a callback credits.
func TestTopUpRequest_ReturnsLocalQr(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)

	before := time.Now().UTC()
	res, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)
	require.NotNil(t, res.TopUp)

	topup := res.TopUp
	assert.True(t, strings.HasPrefix(topup.Reference, "tu_"), "reference = %q", topup.Reference)
	assert.Equal(t, int64(50000), topup.Amount)
	assert.Equal(t, "IDR", topup.Currency)
	assert.Equal(t, "pending", topup.Status)
	assert.Contains(t, topup.QRString, "000201")
	assert.WithinDuration(t, before.Add(15*time.Minute), topup.ExpiresAt, time.Minute)

	// The gateway received our reference, the amount, and the required customer fields.
	assert.Equal(t, 1, h.gateway.calls)
	assert.Equal(t, topup.Reference, h.gateway.lastReq.MerchantRef)
	assert.Equal(t, int64(50000), h.gateway.lastReq.Amount)
	assert.WithinDuration(t, topup.ExpiresAt, h.gateway.lastReq.ExpiresAt, time.Second)
	assert.Equal(t, "Test Customer", h.gateway.lastReq.CustomerName)
	assert.Equal(t, "customer@example.com", h.gateway.lastReq.CustomerEmail)
	assert.Equal(t, "+628123456789", h.gateway.lastReq.CustomerPhone)

	// No redirect URL exists on the response: only the local QR payload.
	raw, err := json.Marshal(topup)
	require.NoError(t, err)
	for _, forbidden := range []string{"redirect", "checkout_url", "pay_url"} {
		assert.NotContains(t, string(raw), forbidden)
	}

	read, err := h.svc.GetTopUp(ctx, 5, topup.Reference)
	require.NoError(t, err)
	assert.Equal(t, topup.Reference, read.Reference)
	assert.Equal(t, int64(50000), read.Amount)
	assert.Equal(t, "pending", read.Status)
	assert.Nil(t, read.PaidAt)

	other, err := h.svc.GetTopUp(ctx, 6, topup.Reference)
	assert.Nil(t, other)
	assertCode(t, err, enum.CodeNotFound)

	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5),
		"no Wallet entry may exist before a verified callback")
}

// AC-WALLET-011: amounts below the configured minimum or above the configured
// maximum are INVALID_PAYLOAD and never reach the gateway or store a row.
func TestTopUpRequest_Bounds(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)

	for _, amount := range []int64{4999, 2_000_001, 0, -1} {
		res, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: amount})
		assert.Nil(t, res)
		assertCode(t, err, enum.CodeInvalidPayload)
	}
	assert.Equal(t, 0, h.gateway.calls, "out-of-bounds amounts must not call the gateway")

	low, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0002", &dto.TopUpRequest{Amount: 5000})
	require.NoError(t, err)
	assert.Equal(t, int64(5000), low.TopUp.Amount)

	high, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0003", &dto.TopUpRequest{Amount: 2_000_000})
	require.NoError(t, err)
	assert.Equal(t, int64(2_000_000), high.TopUp.Amount)

	// A replayed key with another amount is the published idempotency conflict.
	_, err = h.svc.RequestTopUp(ctx, 5, "topup-key-0002", &dto.TopUpRequest{Amount: 6000})
	assertCode(t, err, enum.CodeIdempotencyConflict)
	assert.Equal(t, 2, h.gateway.calls)
}

// AC-WALLET-006: a callback whose signature does not verify is 401 and changes no
// Wallet or Top-Up state.
func TestTripayCallback_RejectsBadSignature(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	created, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)

	body := callbackBody(t, "gw-"+created.TopUp.Reference, created.TopUp.Reference,
		"PAID", 50000, time.Now().UTC().Format(time.RFC3339))
	res, err := h.svc.HandleCallback(ctx, body, "deadbeef", "payment_status")
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeUnauthorized)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))

	stored, err := h.topups.FindByReference(ctx, created.TopUp.Reference)
	require.NoError(t, err)
	assert.Equal(t, entity.TopUpStatusPending, stored.Status)
}

// AC-WALLET-007: a valid signed callback for an unmatched reference is 404 and
// changes no Wallet.
func TestTripayCallback_UnknownReference(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)

	body := callbackBody(t, "gw-missing", "tu_missing", "PAID", 50000,
		time.Now().UTC().Format(time.RFC3339))
	res, err := h.svc.HandleCallback(ctx, body, signCallback(body), "payment_status")
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeNotFound)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))

	// A known merchant_ref with a different gateway reference is still unmatched.
	created, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)
	mismatch := callbackBody(t, "gw-someone-else", created.TopUp.Reference, "PAID", 50000,
		time.Now().UTC().Format(time.RFC3339))
	res, err = h.svc.HandleCallback(ctx, mismatch, signCallback(mismatch), "payment_status")
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeNotFound)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))
}

// AC-WALLET-008: replaying an already-credited callback answers 200 credited:false
// and credits the Wallet no further; one ledger entry exists.
func TestTripayCallback_DuplicateCreditsOnce(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	created, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)

	body := callbackBody(t, "gw-"+created.TopUp.Reference, created.TopUp.Reference,
		"PAID", 50000, time.Now().UTC().Format(time.RFC3339))
	first, err := h.svc.HandleCallback(ctx, body, signCallback(body), "payment_status")
	require.NoError(t, err)
	assert.True(t, first.Credited)
	assert.Equal(t, int64(50000), accountBalance(t, h.ledger, 5))

	second, err := h.svc.HandleCallback(ctx, body, signCallback(body), "payment_status")
	require.NoError(t, err)
	assert.False(t, second.Credited)
	assert.Equal(t, int64(50000), accountBalance(t, h.ledger, 5))

	entries, err := h.ledger.ListEntries(ctx, entity.AccountOwner(5))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, entity.KindTopUp, entries[0].Kind)

	stored, err := h.topups.FindByReference(ctx, created.TopUp.Reference)
	require.NoError(t, err)
	assert.Equal(t, entity.TopUpStatusPaid, stored.Status)
	require.NotNil(t, stored.PaidAt)
}

// AC-WALLET-009: a signed callback whose paid amount differs from the request is
// 422 UNPROCESSABLE_ENTITY and writes no Wallet entry.
func TestTripayCallback_AmountMismatch(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	created, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)

	body := callbackBody(t, "gw-"+created.TopUp.Reference, created.TopUp.Reference,
		"PAID", 45000, time.Now().UTC().Format(time.RFC3339))
	res, err := h.svc.HandleCallback(ctx, body, signCallback(body), "payment_status")
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeUnprocessableEntity)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))

	stored, err := h.topups.FindByReference(ctx, created.TopUp.Reference)
	require.NoError(t, err)
	assert.Equal(t, entity.TopUpStatusPending, stored.Status)
	require.NotNil(t, stored.RawPayload, "a rejected callback body is kept for dispute resolution")
}

// AC-WALLET-010: an unpaid Top-Up past expires_at answers 409 CONFLICT to the
// callback and reads expired; no Wallet changes.
func TestTripayCallback_ExpiredTopUp(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	gatewayRef := "gw-expired"
	expired := &entity.TopUp{
		Reference:        "tu_expired",
		AccountID:        5,
		IdempotencyKey:   "topup-key-0001",
		Amount:           50000,
		Status:           entity.TopUpStatusPending,
		QRString:         "000201",
		ExpiresAt:        time.Now().UTC().Add(-time.Minute),
		GatewayReference: &gatewayRef,
	}
	require.NoError(t, h.topups.Create(ctx, expired))

	read, err := h.svc.GetTopUp(ctx, 5, "tu_expired")
	require.NoError(t, err)
	assert.Equal(t, "expired", read.Status)

	body := callbackBody(t, gatewayRef, "tu_expired", "PAID", 50000,
		time.Now().UTC().Format(time.RFC3339))
	res, err := h.svc.HandleCallback(ctx, body, signCallback(body), "payment_status")
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeConflict)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))

	stored, err := h.topups.FindByReference(ctx, "tu_expired")
	require.NoError(t, err)
	assert.Equal(t, entity.TopUpStatusPending, stored.Status)
	assert.Nil(t, stored.PaidAt)
}

// AC-WALLET-012: a manual Top-Up credits the Wallet once, records the operator's
// Account id on the entry, and refuses a duplicate evidence_ref with 409.
func TestManualTopUp_RecordsActor(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)

	res, err := h.svc.ManualTopUp(ctx, 99, &dto.ManualTopUpRequest{
		AccountID: 5, Amount: 25000, EvidenceRef: "bank-tx-001", Note: "verified transfer",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, uint(5), res.AccountID)
	assert.Equal(t, int64(25000), res.Amount)
	assert.Equal(t, int64(25000), res.Balance)
	assert.NotZero(t, res.EntryID)

	entries, err := h.ledger.ListEntries(ctx, entity.AccountOwner(5))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, entity.KindTopUp, entries[0].Kind)
	assert.Equal(t, int64(25000), entries[0].Amount)
	assert.Equal(t, entity.ReferenceTypeTopUp, entries[0].ReferenceType)
	require.NotNil(t, entries[0].ActorID)
	assert.Equal(t, uint(99), *entries[0].ActorID, "the entry must record the operator's Account id")
	assert.Equal(t, "verified transfer", entries[0].Memo)

	duplicate, err := h.svc.ManualTopUp(ctx, 99, &dto.ManualTopUpRequest{
		AccountID: 5, Amount: 25000, EvidenceRef: "bank-tx-001",
	})
	assert.Nil(t, duplicate)
	assertCode(t, err, enum.CodeConflict)
	assert.Equal(t, int64(25000), accountBalance(t, h.ledger, 5))

	unknown, err := h.svc.ManualTopUp(ctx, 99, &dto.ManualTopUpRequest{
		AccountID: 404, Amount: 10000, EvidenceRef: "bank-tx-002",
	})
	assert.Nil(t, unknown)
	assertCode(t, err, enum.CodeNotFound)

	blankNote, err := h.svc.ManualTopUp(ctx, 99, &dto.ManualTopUpRequest{
		AccountID: 5, Amount: 10000, EvidenceRef: "bank-tx-003", Note: "   ",
	})
	assert.Nil(t, blankNote)
	assertCode(t, err, enum.CodeInvalidPayload)
}

// AC-WALLET-013: the cap applies to Customer Service and not to Admin; over the
// cap is 403, and a debit that would make the balance negative is 409.
func TestWalletAdjust_CapAppliesToCustomerService(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)

	overCap := &dto.AdjustmentRequest{Amount: 250001, Reason: "goodwill correction"}
	res, err := h.svc.Adjust(ctx, 99, userEntity.UserRoleCustomerService, 5, overCap)
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeForbidden)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))

	res, err = h.svc.Adjust(ctx, 99, userEntity.UserRoleAdmin, 5, overCap)
	require.NoError(t, err)
	assert.Equal(t, int64(250001), res.Amount)
	assert.Equal(t, int64(250001), res.Balance)
	assert.NotZero(t, res.EntryID)

	// Exactly the cap is allowed for Customer Service.
	atCap, err := h.svc.Adjust(ctx, 98, userEntity.UserRoleCustomerService, 5,
		&dto.AdjustmentRequest{Amount: 250000, Reason: "within the cap"})
	require.NoError(t, err)
	assert.Equal(t, int64(500001), atCap.Balance)

	entries, err := h.ledger.ListEntries(ctx, entity.AccountOwner(5))
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, entry := range entries {
		assert.Equal(t, entity.KindAdjustment, entry.Kind)
		assert.Equal(t, entity.ReferenceTypeAdjustment, entry.ReferenceType)
		require.NotNil(t, entry.ActorID)
	}
	assert.Equal(t, uint(99), *entries[0].ActorID)
	assert.Equal(t, uint(98), *entries[1].ActorID)
	assert.Equal(t, "within the cap", entries[1].Memo)

	// The cap is symmetric for a debit; Admin may debit beyond it but never below zero.
	negativeOverCap := &dto.AdjustmentRequest{Amount: -250001, Reason: "large refund"}
	_, err = h.svc.Adjust(ctx, 99, userEntity.UserRoleCustomerService, 5, negativeOverCap)
	assertCode(t, err, enum.CodeForbidden)

	tooLargeDebit := &dto.AdjustmentRequest{Amount: -600000, Reason: "too large debit"}
	_, err = h.svc.Adjust(ctx, 99, userEntity.UserRoleAdmin, 5, tooLargeDebit)
	assertCode(t, err, enum.CodeConflict)
	assert.Equal(t, int64(500001), accountBalance(t, h.ledger, 5))

	// Validation precedes the cap: a too-short reason is 400, not 403.
	_, err = h.svc.Adjust(ctx, 99, userEntity.UserRoleCustomerService, 5,
		&dto.AdjustmentRequest{Amount: 999999, Reason: "  no  "})
	assertCode(t, err, enum.CodeInvalidPayload)

	// The response body carries no operator note or reason (AC-WALLET-014).
	raw, err := json.Marshal(atCap)
	require.NoError(t, err)
	for _, forbidden := range []string{"memo", "reason", "note", "actor"} {
		assert.NotContains(t, strings.ToLower(string(raw)), forbidden)
	}
}

// API-WALLET-004's compatibility promise: only payment_status events are handled;
// any other Tripay event is a 200 credited:false no-op so Tripay stops retrying.
// A missing event header is refused as REQUIRED, and a non-paid payment_status
// body without paid_at still answers 200 credited:false.
func TestTripayCallback_IgnoresOtherEvents(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	created, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)

	body := callbackBody(t, "gw-"+created.TopUp.Reference, created.TopUp.Reference,
		"PAID", 50000, time.Now().UTC().Format(time.RFC3339))
	res, err := h.svc.HandleCallback(ctx, body, signCallback(body), "refund_status")
	require.NoError(t, err)
	assert.False(t, res.Credited)

	_, err = h.svc.HandleCallback(ctx, body, signCallback(body), "")
	assertCode(t, err, enum.CodeInvalidPayload)

	expiredBody := []byte(`{"reference":"gw-` + created.TopUp.Reference +
		`","merchant_ref":"` + created.TopUp.Reference +
		`","status":"EXPIRED","total_amount":50000}`)
	res, err = h.svc.HandleCallback(ctx, expiredBody, signCallback(expiredBody), "payment_status")
	require.NoError(t, err)
	assert.False(t, res.Credited)
	assert.Equal(t, int64(0), accountBalance(t, h.ledger, 5))
}

// The stored callback body keeps the Tripay fields for dispute resolution but
// strips card-bearing fields, so no card data lands in the database.
func TestTripayCallback_StoresSanitizedRawPayload(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	created, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)

	raw := []byte(`{"reference":"gw-` + created.TopUp.Reference +
		`","merchant_ref":"` + created.TopUp.Reference +
		`","status":"PAID","total_amount":45000,"paid_at":"2026-01-01T00:00:00Z",` +
		`"card_number":"4111111111111111","customer":{"cvv":"123"}}`)
	_, err = h.svc.HandleCallback(ctx, raw, signCallback(raw), "payment_status")
	assertCode(t, err, enum.CodeUnprocessableEntity)

	stored, err := h.topups.FindByReference(ctx, created.TopUp.Reference)
	require.NoError(t, err)
	require.NotNil(t, stored.RawPayload)
	assert.NotContains(t, *stored.RawPayload, "4111111111111111")
	assert.NotContains(t, *stored.RawPayload, "cvv")
	assert.Contains(t, *stored.RawPayload, created.TopUp.Reference)
}

// AC-WALLET-009/010 at the gateway seam: a gateway outage is PROVIDER_UNAVAILABLE
// and leaves no Top-Up row, so the same key can be retried.
func TestTopUpRequest_GatewayUnavailableStoresNothing(t *testing.T) {
	ctx := context.Background()
	h := newMoneyHarness(t, 5)
	h.gateway.fail = assert.AnError

	res, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	assert.Nil(t, res)
	assertCode(t, err, enum.CodeProviderUnavailable)

	h.gateway.fail = nil
	retry, err := h.svc.RequestTopUp(ctx, 5, "topup-key-0001", &dto.TopUpRequest{Amount: 50000})
	require.NoError(t, err)
	assert.Equal(t, "pending", retry.TopUp.Status)

	var count int64
	require.NoError(t, h.db.Model(&entity.TopUp{}).Count(&count).Error)
	assert.Equal(t, int64(1), count)
}
