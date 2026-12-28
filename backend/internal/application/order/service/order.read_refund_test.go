package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/service"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	settlementDto "vibe-ddd-golang/internal/application/settlement/dto"
	settlementRepository "vibe-ddd-golang/internal/application/settlement/repository"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/response"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (h *harness) apply(t *testing.T, orderID uint) {
	t.Helper()
	sink := service.NewResultSink(
		h.orders, service.NewWalletGateway(h.wallet), h.db, testutil.NewSilentLogger())
	require.NoError(t, sink.Applied(context.Background(),
		provisioningService.Outcome{OrderID: orderID, Reason: "accepted"}))
}

func (h *harness) providerEntries(t *testing.T, providerID uint) []walletEntity.LedgerEntry {
	t.Helper()
	entries, err := h.ledger.ListEntries(context.Background(), walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeProvider, ID: providerID,
	})
	require.NoError(t, err)
	return entries
}

func (h *harness) accountBalance(t *testing.T, accountID uint) int64 {
	t.Helper()
	balance, err := h.ledger.Balance(context.Background(), walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount, ID: accountID,
	})
	require.NoError(t, err)
	return balance
}

func (h *harness) seedOrder(
	t *testing.T, accountID, providerID uint, status entity.OrderStatus, key string,
) *entity.Order {
	t.Helper()
	order := &entity.Order{
		AccountID:        accountID,
		ProviderID:       providerID,
		ProductID:        testProductID,
		CaptiveSessionID: "cs_" + key,
		BasePrice:        5000,
		Margin:           1500,
		FinalPrice:       6500,
		Status:           status,
		IdempotencyKey:   key,
	}
	require.NoError(t, h.orders.Create(context.Background(), order))
	require.NoError(t, h.orders.AppendEvent(context.Background(), &entity.OrderEvent{
		OrderID: order.ID, Status: status, Note: "seeded", At: order.CreatedAt,
	}))
	return order
}

func (h *harness) seedAccount(t *testing.T, phone string) uint {
	t.Helper()
	user := &userEntity.User{
		Name: "Account " + phone, Phone: phone, Password: "hashed",
		Role: userEntity.UserRoleCustomer, Status: userEntity.UserStatusActive,
	}
	require.NoError(t, h.db.Create(user).Error)
	return user.ID
}

func (h *harness) setOrderStatus(t *testing.T, orderID uint, status entity.OrderStatus) {
	t.Helper()
	require.NoError(t, h.db.Model(&entity.Order{}).
		Where("id = ?", orderID).Update("status", status).Error)
}

type allowGate struct{}

func (allowGate) AssertWithdrawable(context.Context, uint) error { return nil }

func (h *harness) providerBalance(t *testing.T) *settlementDto.ProviderBalanceResponse {
	t.Helper()
	logger := testutil.NewSilentLogger()
	withdrawals := settlementRepository.NewWithdrawalRepository(
		params.Params{MainDB: h.db}, logger)
	settlement := settlementService.NewSettlementService(
		withdrawals, h.ledger, service.NewPendingGateway(h.orders),
		allowGate{}, h.cfg, h.db, logger)
	balance, err := settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	return balance
}

// AC-ORDER-019: the owner, Customer Service, and Admin read the same timeline:
// every state change with its timestamp and the Provider adapter's last answer,
// through the single read and both list surfaces, and never a credential password.
func TestOrderTimeline_VisibleToOwnerAndCustomerService(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "timeline-key")

	sink := service.NewResultSink(
		h.orders, service.NewWalletGateway(h.wallet), h.db, testutil.NewSilentLogger())
	require.NoError(t, sink.Awaiting(ctx, provisioningService.Outcome{
		OrderID: order.ID, Reason: "router unreachable",
	}))
	require.NoError(t, sink.Applied(ctx, provisioningService.Outcome{
		OrderID: order.ID, Reason: "accepted",
	}))

	ownerView, err := h.svc.Get(ctx, testAccount, userEntity.UserRoleCustomer, order.ID)
	require.NoError(t, err)
	csView, err := h.svc.Get(ctx, 99, userEntity.UserRoleCustomerService, order.ID)
	require.NoError(t, err)
	require.Len(t, ownerView.Timeline, 3)
	assert.Equal(t, ownerView.Timeline, csView.Timeline)
	assert.Equal(t, "paid", ownerView.Timeline[0].Status)
	assert.Equal(t, "provisioning", ownerView.Timeline[1].Status)
	assert.Contains(t, ownerView.Timeline[1].Note, "router unreachable")
	assert.Equal(t, "active", ownerView.Timeline[2].Status)
	assert.Equal(t, "provider applied credential: accepted", ownerView.Timeline[2].Note)
	for _, entry := range ownerView.Timeline {
		assert.False(t, entry.At.IsZero(), "every timeline row carries its timestamp")
	}

	list, err := h.svc.List(ctx, testAccount, &dto.OrderListQuery{})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	assert.Equal(t, ownerView.Timeline, list.Items[0].Timeline)

	search, err := h.svc.CsSearch(ctx, &dto.CsOrderSearchQuery{AccountID: testAccount})
	require.NoError(t, err)
	require.Len(t, search.Items, 1)
	assert.Equal(t, ownerView.Timeline, search.Items[0].Timeline)

	raw, err := json.Marshal(struct {
		Read   *dto.OrderResponse
		Search *dto.OrderListResponse
	}{ownerView, search})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), `"password"`)
	assert.NotContains(t, string(raw), `"credential"`)
}

// Owner/provider/CS visibility: another Account gets NOT_FOUND, the selling
// Provider's User gets the Order, a Provider User of another Provider gets
// FORBIDDEN, and a Provider User with no membership is refused too.
func TestOrderRead_VisibilityRules(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "read-visibility")

	_, err := h.svc.Get(ctx, testOtherAccount, userEntity.UserRoleCustomer, order.ID)
	assertCode(t, err, enum.CodeNotFound)

	_, err = h.svc.Get(ctx, 99, userEntity.UserRoleAdmin, order.ID)
	require.NoError(t, err)

	h.providers.memberProvider = testProviderID
	_, err = h.svc.Get(ctx, 77, userEntity.UserRoleProvider, order.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, h.providers.memberCalls)

	h.providers.memberProvider = testProviderID + 1
	_, err = h.svc.Get(ctx, 78, userEntity.UserRoleProvider, order.ID)
	assertCode(t, err, enum.CodeForbidden)

	h.providers.memberErr = response.NewForbiddenException("provider membership required")
	_, err = h.svc.Get(ctx, 79, userEntity.UserRoleProvider, order.ID)
	assertCode(t, err, enum.CodeForbidden)

	_, err = h.svc.Get(ctx, testAccount, userEntity.UserRoleCustomer, 99999)
	assertCode(t, err, enum.CodeNotFound)
}

// API-ORDER-004: the owner's history contains only its own Orders, paginates
// with the metadata block, and filters by status.
func TestOrderList_ScopesToOwnerAndPaginates(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 100000)
	h.credit(t, testOtherAccount, 50000)
	first := h.checkout(t, testAccount, "list-key-1")
	h.checkout(t, testAccount, "list-key-2")
	h.checkout(t, testAccount, "list-key-3")
	foreign := h.checkout(t, testOtherAccount, "list-key-4")
	h.setOrderStatus(t, first.ID, entity.OrderStatusProvisioning)

	page1, err := h.svc.List(ctx, testAccount, &dto.OrderListQuery{Page: 1, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, dto.PageMeta{Page: 1, PageSize: 2, Total: 3}, page1.Meta)
	require.Len(t, page1.Items, 2)
	for _, item := range page1.Items {
		assert.NotEqual(t, foreign.ID, item.ID)
	}

	page2, err := h.svc.List(ctx, testAccount, &dto.OrderListQuery{Page: 2, PageSize: 2})
	require.NoError(t, err)
	assert.Len(t, page2.Items, 1)
	assert.Equal(t, first.ID, page2.Items[0].ID, "newest first leaves the oldest on page two")

	filtered, err := h.svc.List(ctx, testAccount, &dto.OrderListQuery{Status: "provisioning"})
	require.NoError(t, err)
	require.Len(t, filtered.Items, 1)
	assert.Equal(t, first.ID, filtered.Items[0].ID)

	clamped, err := h.svc.List(ctx, testAccount, &dto.OrderListQuery{Page: -1, PageSize: 1000})
	require.NoError(t, err)
	assert.Equal(t, 1, clamped.Meta.Page)
	assert.Equal(t, 100, clamped.Meta.PageSize)

	zero, err := h.svc.List(ctx, 0, &dto.OrderListQuery{})
	require.NoError(t, err)
	assert.Empty(t, zero.Items)
	assert.Zero(t, zero.Meta.Total)
}

// API-CS-001: Customer Service searches across Accounts by account, Provider,
// exact phone, and status.
func TestCsOrderSearch_FiltersOrders(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	phone1 := "+628111111111"
	phone2 := "+628222222222"
	account1 := h.seedAccount(t, phone1)
	account2 := h.seedAccount(t, phone2)

	match := h.seedOrder(t, account1, testProviderID, entity.OrderStatusManualReview, "cs-key-1")
	otherProvider := h.seedOrder(t, account1, testProviderID+1, entity.OrderStatusActive, "cs-key-2")
	otherAccount := h.seedOrder(t, account2, testProviderID, entity.OrderStatusManualReview, "cs-key-3")

	cases := []struct {
		name   string
		query  dto.CsOrderSearchQuery
		wantID uint
	}{
		{name: "account", query: dto.CsOrderSearchQuery{AccountID: account2}, wantID: otherAccount.ID},
		{name: "provider", query: dto.CsOrderSearchQuery{ProviderID: testProviderID + 1}, wantID: otherProvider.ID},
		{name: "phone exact", query: dto.CsOrderSearchQuery{Phone: phone1}, wantID: 0},
		{name: "status", query: dto.CsOrderSearchQuery{Status: "active"}, wantID: otherProvider.ID},
		{
			name: "combined",
			query: dto.CsOrderSearchQuery{
				AccountID: account1, ProviderID: testProviderID,
				Phone: phone1, Status: "manual_review",
			},
			wantID: match.ID,
		},
		{name: "partial phone does not match", query: dto.CsOrderSearchQuery{Phone: "+628111"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			query := tc.query
			res, err := h.svc.CsSearch(ctx, &query)
			require.NoError(t, err)
			if tc.name == "phone exact" {
				require.Len(t, res.Items, 2, "both Orders of the phone's Account match")
				for _, item := range res.Items {
					assert.NotEqual(t, otherAccount.ID, item.ID)
				}
				return
			}
			if tc.wantID == 0 {
				assert.Empty(t, res.Items)
				assert.Equal(t, int64(0), res.Meta.Total)
				return
			}
			require.Len(t, res.Items, 1)
			assert.Equal(t, tc.wantID, res.Items[0].ID)
			assert.Equal(t, int64(1), res.Meta.Total)
		})
	}
}

// AC-SETTLE-004: a Customer-Service refund of a credited Order credits the
// Wallet once, writes the Provider reversal of the same base amount, records the
// reason on the timeline, and releases the credential.
func TestOrderRefund_WritesReversalEntry(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "refund-key")
	h.apply(t, order.ID)

	before := h.providerEntries(t, testProviderID)
	require.Len(t, before, 1)
	require.Equal(t, walletEntity.KindEarning, before[0].Kind)
	require.Equal(t, int64(5000), before[0].Amount)

	res, err := h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, order.ID,
		&dto.RefundRequest{Reason: "service not delivered"})
	require.NoError(t, err)
	assert.Equal(t, order.ID, res.OrderID)
	assert.Equal(t, entity.OrderStatusRejected.String(), res.Status)
	assert.True(t, res.Refunded)

	assert.Equal(t, int64(50000), h.accountBalance(t, testAccount), "the final price is returned")
	after := h.providerEntries(t, testProviderID)
	require.Len(t, after, 2)
	assert.Equal(t, walletEntity.KindReversal, after[1].Kind)
	assert.Equal(t, int64(-5000), after[1].Amount, "the reversal equals the base price earning")
	assert.Equal(t, order.ID, after[1].ReferenceID)
	require.NotNil(t, after[1].ActorID)
	assert.Equal(t, uint(99), *after[1].ActorID, "the operator is recorded on the reversal")

	refunds := 0
	for _, entry := range h.entries(t, testAccount) {
		if entry.Kind == walletEntity.KindRefund {
			refunds++
			require.NotNil(t, entry.ActorID)
			assert.Equal(t, uint(99), *entry.ActorID, "the operator is recorded on the refund")
		}
	}
	assert.Equal(t, 1, refunds)

	balance := h.providerBalance(t)
	assert.Zero(t, balance.Available)
	assert.Zero(t, balance.Held)
	assert.Zero(t, balance.Claimed)
	require.Len(t, balance.Entries, 2)
	assert.Equal(t, "reversal", balance.Entries[1].Kind)
	assert.Equal(t, int64(-5000), balance.Entries[1].Amount)

	timeline, err := h.orders.ListTimeline(ctx, order.ID)
	require.NoError(t, err)
	last := timeline[len(timeline)-1]
	assert.Equal(t, entity.OrderStatusRejected, last.Status)
	assert.Equal(t, "service not delivered", last.Note)
	assert.Contains(t, h.provision.released, order.ID, "the credential is retired")
}

// API-CS-002: a repeat on an already-refunded Order is 200 with refunded false
// and writes no second refund, reversal, or timeline row.
func TestOrderRefund_RepeatIsIdempotent(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "refund-repeat")
	h.apply(t, order.ID)

	first, err := h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, order.ID,
		&dto.RefundRequest{Reason: "service not delivered"})
	require.NoError(t, err)
	require.True(t, first.Refunded)

	second, err := h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, order.ID,
		&dto.RefundRequest{Reason: "service not delivered"})
	require.NoError(t, err)
	assert.False(t, second.Refunded)
	assert.Equal(t, entity.OrderStatusRejected.String(), second.Status)
	assert.Len(t, h.providerEntries(t, testProviderID), 2)
	assert.Equal(t, int64(3), h.count(t, &entity.OrderEvent{}),
		"paid, active, and one refund row only")
}

// API-CS-002: an uncredited Order refunds the Wallet but writes no Provider entry.
func TestOrderRefund_UncreditedOrderWritesNoProviderEntry(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.credit(t, testAccount, 50000)
	order := h.checkout(t, testAccount, "refund-uncredited")
	h.setOrderStatus(t, order.ID, entity.OrderStatusManualReview)

	res, err := h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, order.ID,
		&dto.RefundRequest{Reason: "retry window exhausted"})
	require.NoError(t, err)
	assert.True(t, res.Refunded)
	assert.Empty(t, h.providerEntries(t, testProviderID))
	assert.Equal(t, int64(50000), h.accountBalance(t, testAccount))
}

// API-CS-002 refusal rows: paid before dispatch and cancelled are not refundable;
// the cap applies to Customer Service but not Admin; reason bounds are trimmed.
func TestOrderRefund_RefusesIneligibleOrders(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.cfg.Marketplace.AdjustmentCap = 10000
	h.credit(t, testAccount, 100000)
	paid := h.checkout(t, testAccount, "refund-paid")

	_, err := h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, paid.ID,
		&dto.RefundRequest{Reason: "not yet dispatched"})
	assertCode(t, err, enum.CodeConflict)

	h.catalog.quote.Snapshot.BasePrice = 20000
	h.catalog.quote.Snapshot.FinalPrice = 25000
	expensive := h.checkout(t, testAccount, "refund-expensive")
	_, err = h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, expensive.ID,
		&dto.RefundRequest{Reason: "above the cap and paid"})
	assertCode(t, err, enum.CodeConflict)
	h.setOrderStatus(t, expensive.ID, entity.OrderStatusActive)
	_, err = h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, expensive.ID,
		&dto.RefundRequest{Reason: "above the cap"})
	assertCode(t, err, enum.CodeForbidden)

	adminRes, err := h.svc.Refund(ctx, 99, userEntity.UserRoleAdmin, expensive.ID,
		&dto.RefundRequest{Reason: "admin approved refund"})
	require.NoError(t, err)
	assert.True(t, adminRes.Refunded)

	h.catalog.quote.Snapshot.BasePrice = 5000
	h.catalog.quote.Snapshot.FinalPrice = 6500
	small := h.checkout(t, testAccount, "refund-reason")
	h.setOrderStatus(t, small.ID, entity.OrderStatusManualReview)
	_, err = h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, small.ID,
		&dto.RefundRequest{Reason: "   four   "})
	assertCode(t, err, enum.CodeInvalidPayload)
	_, err = h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, small.ID,
		&dto.RefundRequest{Reason: strings.Repeat("r", 301)})
	assertCode(t, err, enum.CodeInvalidPayload)

	res, err := h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, small.ID,
		&dto.RefundRequest{Reason: "  valid  "})
	require.NoError(t, err)
	assert.True(t, res.Refunded)
	events, err := h.orders.ListTimeline(ctx, small.ID)
	require.NoError(t, err)
	assert.Equal(t, "valid", events[len(events)-1].Note, "stored reason is trimmed")

	customered := h.checkout(t, testAccount, "refund-cancelled")
	_, err = h.svc.Cancel(ctx, testAccount, customered.ID, &dto.CancelRequest{})
	require.NoError(t, err)
	_, err = h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, customered.ID,
		&dto.RefundRequest{Reason: "already cancelled"})
	assertCode(t, err, enum.CodeConflict)

	_, err = h.svc.Refund(ctx, 99, userEntity.UserRoleCustomerService, 99999,
		&dto.RefundRequest{Reason: "unknown order"})
	assertCode(t, err, enum.CodeNotFound)
}

type scopeStub struct {
	providerID uint
	err        error
}

func (s scopeStub) ProviderIDForUser(context.Context, uint) (uint, error) {
	return s.providerID, s.err
}

// The real provider adapter maps a missing membership to FORBIDDEN rather than
// letting a provider Role read Orders without a Provider.
func TestProviderGateway_MapsMembershipAnswers(t *testing.T) {
	ctx := context.Background()
	missing := service.NewProviderGateway(nil, scopeStub{err: middleware.ErrNoMembership})
	_, err := missing.MemberProviderID(ctx, 77)
	assertCode(t, err, enum.CodeForbidden)

	broken := service.NewProviderGateway(nil, scopeStub{err: assert.AnError})
	_, err = broken.MemberProviderID(ctx, 77)
	assertCode(t, err, enum.CodeInternalError)

	ok := service.NewProviderGateway(nil, scopeStub{providerID: testProviderID})
	providerID, err := ok.MemberProviderID(ctx, 77)
	require.NoError(t, err)
	assert.Equal(t, testProviderID, providerID)
}
