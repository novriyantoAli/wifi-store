package service_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/provider/dto"
	"vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provider/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func testConfig() *config.Config {
	cfg := &config.Config{}
	cfg.App.Environment = enum.DEVELOPMENT
	cfg.Marketplace.MarginMin = 0
	cfg.Marketplace.MarginMax = 100000
	return cfg
}

// stubBalance is the settlement read API-PROV-005 embeds; the settlement domain
// proves the derivation, and this double proves the port is wired into the body.
type stubBalance struct{ balance dto.ProviderBalance }

func (s stubBalance) ProviderBalance(
	context.Context, uint,
) (*dto.ProviderBalance, error) {
	balance := s.balance
	return &balance, nil
}

func newService(
	repo *testutil.MockProviderRepository, users *testutil.MockUserRepository,
) service.ProviderService {
	return service.NewProviderService(
		repo, users, stubBalance{}, testutil.PassthroughTransactor{},
		testConfig(), testutil.NewSilentLogger(),
	)
}

func assertCode(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	require.Error(t, err)
	ae, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, ae.Code)
}

func applyRequest() *dto.ApplyProviderRequest {
	return &dto.ApplyProviderRequest{
		Name:      "Kopi Net",
		LegalName: "Kopi Net Digital",
		Bank: dto.BankDetail{
			BankName:      "BCA",
			AccountNumber: "1234567890",
			AccountHolder: "Kopi Net Digital",
		},
		Adapter:      dto.Adapter{Kind: "pull"},
		ContactPhone: "081234567890",
	}
}

// AC-PROV-004: a bank account whose holder is not the legal name is rejected
// before any Provider is stored.
func TestProviderApply_BankHolderMismatchRejected(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	req := applyRequest()
	req.Bank.AccountHolder = "Someone Else"

	_, err := newService(repo, users).Apply(context.Background(), 1, req)
	assertCode(t, err, enum.CodeInvalidPayload)

	users.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

// AC-PROV-005: a rejection records its reason, its Admin, and leaves the
// applicant's Role untouched.
func TestProviderDecision_RejectRecordsReason(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	pending := &entity.Provider{
		ID:          7,
		Name:        "Kopi Net",
		Status:      entity.ProviderStatusPending,
		AdapterKind: entity.AdapterKindPull,
	}
	repo.On("GetByID", mock.Anything, uint(7)).Return(pending, nil)

	var updated *entity.Provider
	repo.On("Decide", mock.Anything, mock.AnythingOfType("*entity.Provider"), entity.ProviderStatusPending).
		Run(func(args mock.Arguments) { updated = args.Get(1).(*entity.Provider) }).
		Return(nil)

	reason := "bank account could not be verified"
	res, err := newService(repo, users).Decide(context.Background(), 99, 7, &dto.DecisionRequest{
		Decision: "reject",
		Reason:   &reason,
	})
	require.NoError(t, err)

	require.NotNil(t, updated)
	assert.Equal(t, entity.ProviderStatusRejected, updated.Status)
	require.NotNil(t, updated.RejectionReason)
	assert.Equal(t, reason, *updated.RejectionReason)
	require.NotNil(t, updated.DecidedBy)
	assert.Equal(t, uint(99), *updated.DecidedBy)
	assert.NotNil(t, updated.DecidedAt)
	assert.Equal(t, "rejected", res.Status)

	repo.AssertNotCalled(t, "CreateMember", mock.Anything, mock.Anything)
	users.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

// AC-PROV-010: one switch set leaves the other exactly as requested. The write
// is a full replacement of both columns, so a handler cannot accidentally clear
// or preserve one of them.
func TestProviderSwitches_Independent(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).
		Return(&entity.Provider{ID: 3, Status: entity.ProviderStatusApproved}, nil)

	var gotSales, gotSettlement bool
	var writes int
	repo.On("UpdateSwitches", mock.Anything, uint(3), mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			writes++
			gotSales = args.Bool(2)
			gotSettlement = args.Bool(3)
		}).
		Return(nil)

	sales := true
	frozen := false
	res, err := newService(repo, users).SetSwitches(context.Background(), 99, 3, &dto.SetSwitchesRequest{
		SalesSuspended:   &sales,
		SettlementFrozen: &frozen,
	})
	require.NoError(t, err)
	assert.True(t, res.SalesSuspended)
	assert.False(t, res.SettlementFrozen)
	assert.True(t, gotSales)
	assert.False(t, gotSettlement)
	assert.Equal(t, 1, writes)

	repo.On("GetByID", mock.Anything, uint(3)).
		Return(&entity.Provider{ID: 3, Status: entity.ProviderStatusApproved, SalesSuspended: true}, nil)
	sales = false
	frozen = true
	res, err = newService(repo, users).SetSwitches(context.Background(), 99, 3, &dto.SetSwitchesRequest{
		SalesSuspended:   &sales,
		SettlementFrozen: &frozen,
	})
	require.NoError(t, err)
	assert.False(t, res.SalesSuspended)
	assert.True(t, res.SettlementFrozen)
	assert.False(t, gotSales)
	assert.True(t, gotSettlement)
}

// AC-PROV-007: sales_suspended makes the Provider unpurchasable, which is what
// checkout consults before creating an Order.
func TestProviderSwitches_SalesSuspendedBlocksCheckout(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).Return(&entity.Provider{
		ID: 3, Status: entity.ProviderStatusApproved, SalesSuspended: true,
	}, nil)

	_, err := newService(repo, users).Sellable(context.Background(), 3)
	assertCode(t, err, enum.CodeProductUnavailable)
}

// AC-PROV-008: a Provider suspended for sales still exposes its adapter
// configuration, so Orders accepted before the switch finish provisioning.
func TestProviderSwitches_SuspendedProviderStillProvisions(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	endpoint := "https://provider.example.com:9443"
	fingerprint := "sha256:abcdef"
	repo.On("GetByID", mock.Anything, uint(3)).Return(&entity.Provider{
		ID:                            3,
		Status:                        entity.ProviderStatusApproved,
		SalesSuspended:                true,
		AdapterKind:                   entity.AdapterKindGRPC,
		AdapterEndpoint:               endpoint,
		AdapterCertificateFingerprint: &fingerprint,
	}, nil)

	cfg, err := newService(repo, users).ProvisioningConfig(context.Background(), 3)
	require.NoError(t, err)
	assert.Equal(t, "grpc", cfg.AdapterKind)
	assert.Equal(t, endpoint, cfg.AdapterEndpoint)
	require.NotNil(t, cfg.CertificateFingerprint)
	assert.Equal(t, fingerprint, *cfg.CertificateFingerprint)
}

// AC-PROV-006: a pending Provider cannot withdraw. The gate is the same
// predicate the frozen switch uses, so approval is a condition on its own.
func TestProviderWithdrawable_PendingBlocked(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).Return(&entity.Provider{
		ID: 3, Status: entity.ProviderStatusPending,
	}, nil)

	err := newService(repo, users).AssertWithdrawable(context.Background(), 3)
	assertCode(t, err, enum.CodeSettlementBlocked)
}

// AC-PROV-009: settlement_frozen blocks a withdrawal without touching the
// ability to earn from accepted provisioning.
func TestProviderSwitches_FrozenSettlementBlocksWithdrawal(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).Return(&entity.Provider{
		ID: 3, Status: entity.ProviderStatusApproved, SettlementFrozen: true,
	}, nil)

	err := newService(repo, users).AssertWithdrawable(context.Background(), 3)
	assertCode(t, err, enum.CodeSettlementBlocked)
}

// An unapproved Provider cannot sell either: approval is checked independently
// of the switches.
func TestProviderSellable_UnapprovedRejected(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).
		Return(&entity.Provider{ID: 3, Status: entity.ProviderStatusPending}, nil)

	_, err := newService(repo, users).Sellable(context.Background(), 3)
	assertCode(t, err, enum.CodeProductUnavailable)
}

// TestProviderDecision_ApproveRequiresFingerprintForGRPC keeps the contract's
// grpc-only approval rule at the service seam.
func TestProviderDecision_ApproveRequiresFingerprintForGRPC(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).Return(&entity.Provider{
		ID: 3, Status: entity.ProviderStatusPending, AdapterKind: entity.AdapterKindGRPC,
	}, nil)

	_, err := newService(repo, users).Decide(context.Background(), 99, 3, &dto.DecisionRequest{
		Decision: "approve",
	})
	assertCode(t, err, enum.CodeInvalidPayload)
	repo.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything)
}

// TestProviderDecision_ApproveGrantsRoleWithMembership uses a real database so
// the approval transaction (Provider + membership + Account Role) is observable.
func TestProviderDecision_GrantsProviderRole(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	users := userRepo(t, db)
	providers := providerRepo(t, db)

	account := activeAccount()
	require.NoError(t, users.Create(context.Background(), account))
	provider := pendingProvider(account.ID)
	require.NoError(t, providers.Create(context.Background(), provider))

	svc := service.NewProviderService(
		providers, users, stubBalance{}, db, testConfig(), testutil.NewSilentLogger(),
	)
	fingerprint := "sha256:abcdef"
	res, err := svc.Decide(context.Background(), 99, provider.ID, &dto.DecisionRequest{
		Decision:               "approve",
		CertificateFingerprint: &fingerprint,
	})
	require.NoError(t, err)
	assert.Equal(t, "approved", res.Status)

	stored, err := providers.GetByID(context.Background(), provider.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProviderStatusApproved, stored.Status)
	require.NotNil(t, stored.DecidedBy)
	assert.Equal(t, uint(99), *stored.DecidedBy)

	member, err := providers.GetMemberByUserID(context.Background(), account.ID)
	require.NoError(t, err)
	assert.Equal(t, provider.ID, member.ProviderID)

	reloaded, err := users.GetByID(context.Background(), account.ID)
	require.NoError(t, err)
	assert.Equal(t, userEntity.UserRoleProvider, reloaded.Role)
}

// AC-PROV-001: applying stores a pending Provider, its pull token hash, and no
// membership until approval.
func TestProviderApply_CreatesPending(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	users := userRepo(t, db)
	providers := providerRepo(t, db)

	account := activeAccount()
	require.NoError(t, users.Create(context.Background(), account))

	svc := service.NewProviderService(
		providers, users, stubBalance{}, db, testConfig(), testutil.NewSilentLogger(),
	)
	res, err := svc.Apply(context.Background(), account.ID, applyRequest())
	require.NoError(t, err)

	assert.Equal(t, "pending", res.Status)
	assert.Equal(t, "Kopi Net", res.Name)
	require.NotNil(t, res.Provisioning)
	assert.NotEmpty(t, res.Provisioning.Token)

	stored, err := providers.GetByOwnerUserID(context.Background(), account.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.ProviderStatusPending, stored.Status)
	require.NotNil(t, stored.ProvisioningTokenHash)
	assert.NotEqual(t, res.Provisioning.Token, *stored.ProvisioningTokenHash)
	assert.Len(t, *stored.ProvisioningTokenHash, 64)
	assert.Zero(t, stored.Margin)

	_, err = providers.GetMemberByUserID(context.Background(), account.ID)
	require.Error(t, err)

	reloaded, err := users.GetByID(context.Background(), account.ID)
	require.NoError(t, err)
	assert.Equal(t, userEntity.UserRoleCustomer, reloaded.Role)
}

// AC-PROV-001: a second application by the same Account conflicts.
func TestProviderApply_SecondApplicationConflicts(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	users := userRepo(t, db)
	providers := providerRepo(t, db)

	account := activeAccount()
	require.NoError(t, users.Create(context.Background(), account))

	svc := service.NewProviderService(
		providers, users, stubBalance{}, db, testConfig(), testutil.NewSilentLogger(),
	)
	_, err = svc.Apply(context.Background(), account.ID, applyRequest())
	require.NoError(t, err)

	_, err = svc.Apply(context.Background(), account.ID, applyRequest())
	assertCode(t, err, enum.CodeConflict)
}

// The contract makes a Provider name unique among non-rejected Providers, not
// just unique per applicant.
func TestProviderApply_DuplicateNameConflicts(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	users := userRepo(t, db)
	providers := providerRepo(t, db)

	first := activeAccount()
	require.NoError(t, users.Create(context.Background(), first))
	second := activeAccount()
	second.Phone = "+6281234567891"
	require.NoError(t, users.Create(context.Background(), second))

	svc := service.NewProviderService(
		providers, users, stubBalance{}, db, testConfig(), testutil.NewSilentLogger(),
	)
	_, err = svc.Apply(context.Background(), first.ID, applyRequest())
	require.NoError(t, err)

	_, err = svc.Apply(context.Background(), second.ID, applyRequest())
	assertCode(t, err, enum.CodeConflict)
}

// One person operates one Provider (ADR 0006), so an Account that already has a
// membership cannot apply for another Provider.
func TestProviderApply_ExistingMembershipConflicts(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	users := userRepo(t, db)
	providers := providerRepo(t, db)

	account := activeAccount()
	require.NoError(t, users.Create(context.Background(), account))
	require.NoError(t, providers.CreateMember(context.Background(), &entity.ProviderMember{
		ProviderID: 999,
		UserID:     account.ID,
	}))

	svc := service.NewProviderService(
		providers, users, stubBalance{}, db, testConfig(), testutil.NewSilentLogger(),
	)
	_, err = svc.Apply(context.Background(), account.ID, applyRequest())
	assertCode(t, err, enum.CodeConflict)
}

// API-PROV-005: the Provider is the one resolved from membership, so the caller
// cannot ask for another Provider's profile.
func TestProviderMe_ReturnsTheMembershipProvider(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	repo.On("GetByID", mock.Anything, uint(42)).Return(&entity.Provider{
		ID:               42,
		Name:             "Kopi Net",
		Status:           entity.ProviderStatusApproved,
		SalesSuspended:   true,
		SettlementFrozen: false,
	}, nil)

	svc := service.NewProviderService(
		repo, new(testutil.MockUserRepository),
		stubBalance{balance: dto.ProviderBalance{
			Available: 250000, Pending: 5000, Held: 10000, Claimed: 100000, Currency: "IDR",
		}},
		testutil.PassthroughTransactor{}, testConfig(), testutil.NewSilentLogger(),
	)
	res, err := svc.Me(context.Background(), 42)

	require.NoError(t, err)
	assert.Equal(t, uint(42), res.ID)
	assert.Equal(t, "Kopi Net", res.Name)
	assert.Equal(t, string(entity.ProviderStatusApproved), res.Status)
	assert.True(t, res.SalesSuspended)
	assert.False(t, res.SettlementFrozen)
	assert.Equal(t, "IDR", res.Balance.Currency)
	// API-PROV-005 embeds the settlement derivation, not a second copy of it.
	assert.Equal(t, int64(250000), res.Balance.Available)
	assert.Equal(t, int64(5000), res.Balance.Pending)
	assert.Equal(t, int64(10000), res.Balance.Held)
	assert.Equal(t, int64(100000), res.Balance.Claimed)
}

// A membership that outlives its Provider has nothing to show; the response is a
// 404 rather than an empty profile.
func TestProviderMe_UnknownProviderNotFound(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	repo.On("GetByID", mock.Anything, uint(404)).
		Return(nil, gorm.ErrRecordNotFound)

	_, err := newService(repo, new(testutil.MockUserRepository)).Me(context.Background(), 404)

	assertCode(t, err, enum.CodeNotFound)
}

// AC-PROV-013: nobody approves the Provider they own. The route group already
// refuses a `provider` Role, so this is the second lock: it holds even for an
// Account whose Role and ownership disagree.
func TestProviderDecision_AdminCannotApproveOwnProvider(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)

	repo.On("GetByID", mock.Anything, uint(3)).Return(&entity.Provider{
		ID:          3,
		Name:        "Kopi Net",
		Status:      entity.ProviderStatusPending,
		OwnerUserID: 99,
		AdapterKind: entity.AdapterKindPull,
	}, nil)

	_, err := newService(repo, users).Decide(context.Background(), 99, 3, &dto.DecisionRequest{
		Decision: "approve",
	})

	assertCode(t, err, enum.CodeForbidden)
	repo.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "CreateMember", mock.Anything, mock.Anything)
	users.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

// API-PROV-006/007's authentication: an unknown or rotated pull token is
// UNAUTHORIZED before any credential can be named.
func TestProviderProvisioningByToken_UnknownIsUnauthorized(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)
	repo.On("GetByProvisioningTokenHash", mock.Anything, mock.Anything).
		Return(nil, gorm.ErrRecordNotFound)

	_, err := newService(repo, users).ProvisioningByToken(context.Background(), "rotated")
	assertCode(t, err, enum.CodeUnauthorized)
}

// API-PROV-006: a rejected Provider is FORBIDDEN even when its token still
// resolves, so rotation and rejection answer differently.
func TestProviderProvisioningByToken_RejectedIsForbidden(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)
	repo.On("GetByProvisioningTokenHash", mock.Anything, mock.Anything).
		Return(&entity.Provider{
			ID:     7,
			Key:    "kopi-net",
			Status: entity.ProviderStatusRejected,
		}, nil)

	_, err := newService(repo, users).ProvisioningByToken(context.Background(), "still-stored")
	assertCode(t, err, enum.CodeForbidden)
}

// API-PROV-006: the resolved config carries the Provider key and adapter facts, and
// never the token's plaintext (it is not stored).
func TestProviderProvisioningByToken_ResolvesTheAdapterConfig(t *testing.T) {
	repo := new(testutil.MockProviderRepository)
	users := new(testutil.MockUserRepository)
	repo.On("GetByProvisioningTokenHash", mock.Anything, mock.Anything).
		Return(&entity.Provider{
			ID:                    7,
			Key:                   "kopi-net",
			Status:                entity.ProviderStatusApproved,
			SalesSuspended:        true,
			AdapterKind:           entity.AdapterKindPull,
			ProvisioningTokenHash: new(string),
		}, nil)

	cfg, err := newService(repo, users).ProvisioningByToken(context.Background(), "token")
	require.NoError(t, err)
	assert.Equal(t, uint(7), cfg.ProviderID)
	assert.Equal(t, "kopi-net", cfg.ProviderKey)
	assert.Equal(t, string(entity.AdapterKindPull), cfg.AdapterKind)
}
