package service_test

import (
	"context"
	"testing"

	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provisioning/dto"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AC-ORDER-010: a definitive rejection moves the Order to rejected, records the
// failure kind, and refunds the Wallet once — a repeated acknowledgement writes
// no second refund.
func TestProvisioning_DefinitiveRejectionRefundsOnce(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	credential := h.credential(orderID)

	first, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username,
		Result: dto.ResultRejected, Reason: "unknown profile",
	})
	require.NoError(t, err)
	require.Len(t, first.Rejected, 1)
	assert.Equal(t, "unknown profile", first.Rejected[0].Reason)

	rejected := h.order(orderID)
	assert.Equal(t, orderEntity.OrderStatusRejected, rejected.Status)
	assert.Equal(t, orderEntity.FailureKindProviderRejected.String(), rejected.FailureKind)
	assert.Len(t, h.refundEntries(orderID), 1)
	assert.Equal(t, int64(1), h.refundCount(orderID))

	repeat, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username,
		Result: dto.ResultRejected, Reason: "unknown profile",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, repeat.AlreadyAcknowledged)
	assert.Empty(t, repeat.Rejected)
	assert.Equal(t, int64(1), h.refundCount(orderID), "a repeat must not refund twice")
	assert.Len(t, h.refundEntries(orderID), 1)
}

// API-PROV-007's applied half: the acknowledgement moves the Order active, and a
// repeat is a reported no-op.
func TestAcknowledge_AppliedMovesActiveAndIsIdempotent(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	credential := h.credential(orderID)

	first, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username,
		Result: dto.ResultApplied, Reason: "profile applied",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, first.Accepted)
	assert.Equal(t, 0, first.AlreadyAcknowledged)
	assert.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)
	events, err := h.orders.ListTimeline(context.Background(), orderID)
	require.NoError(t, err)
	require.NotEmpty(t, events)
	assert.Contains(t, events[len(events)-1].Note, "profile applied",
		"the Provider's accepted answer is on the timeline")

	repeat, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username, Result: dto.ResultApplied,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, repeat.Accepted)
	assert.Equal(t, 1, repeat.AlreadyAcknowledged)
	assert.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)
	assert.Empty(t, h.refundEntries(orderID))
}

// API-PROV-007: an applied answer clears a retry the failure path scheduled, so an
// answered credential never carries a stale due time.
func TestAcknowledge_AppliedClearsScheduledRetry(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeUnavailable, "i/o timeout")
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	credential := h.credential(orderID)
	require.NotNil(t, credential.NextAttemptAt)

	_, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username, Result: dto.ResultApplied,
	})
	require.NoError(t, err)
	assert.Nil(t, h.credential(orderID).NextAttemptAt)
	assert.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)
}

// API-PROV-007: a username that is not the Order's is CONFLICT and changes
// nothing.
func TestAcknowledge_UsernameMustBelongToOrder(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID

	_, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: "hs_not_this_orders", Result: dto.ResultApplied,
	})
	require.Error(t, err)
	assert.Equal(t, enum.CodeConflict, appCode(t, err))
	assert.Equal(t, orderEntity.OrderStatusProvisioning, h.order(orderID).Status)
}

// API-PROV-007: an Order the service already retired has no awaiting
// provisioning; acknowledging it is the contract's one conflict, not a repeat.
func TestAcknowledge_CancelledOrderConflicts(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	credential := h.credential(orderID)

	// A pull Order is provisioning, so cancellation is refused by the Order
	// domain; retire the credential the way a cancellation before dispatch does,
	// then acknowledge it.
	require.NoError(t, h.prov.Release(context.Background(), orderID))
	_, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username, Result: dto.ResultApplied,
	})
	require.Error(t, err)
	assert.Equal(t, enum.CodeConflict, appCode(t, err))
	assert.Equal(t, int64(0), h.refundCount(orderID))
}

// API-PROV-007's bound: 1-200 items, enforced by the service even without the
// HTTP seam.
func TestAcknowledge_RejectsOversizedBatch(t *testing.T) {
	h := newHarness(t)
	items := make([]dto.AcknowledgeItem, maxAcknowledgeItems+1)
	_, err := h.acknowledge(items...)
	require.Error(t, err)
	assert.Equal(t, enum.CodeInvalidPayload, appCode(t, err))
}

const maxAcknowledgeItems = 200

// API-PROV-006's authentication: an unknown or rotated token is UNAUTHORIZED,
// and no document is produced.
func TestPullScript_UnknownTokenUnauthorized(t *testing.T) {
	h := newHarness(t)
	_, err := h.prov.PullScript(context.Background(), "rotated-token", dto.FormatRSC)
	require.Error(t, err)
	assert.Equal(t, enum.CodeUnauthorized, appCode(t, err))
}

// A cancellation before dispatch retires the credential so the pull document
// stops serving it: the previous binding must not be reusable (AC-ORDER-016's
// retirement half, API-PROV-006's "already acknowledged" rule).
func TestPullScript_OmitsReleasedCredentials(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	credential := h.credential(res.Order.ID)

	before, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	assert.Contains(t, before.Body, credential.Username)

	require.NoError(t, h.prov.Release(context.Background(), res.Order.ID))
	after, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	assert.NotContains(t, after.Body, credential.Username)
}

// appCode is the envelope code an AppError carries, asserted for the contract's
// failure rows.
func appCode(t *testing.T, err error) enum.ResultCode {
	t.Helper()
	appErr, ok := response.As(err)
	require.True(t, ok, "want a business AppError, got %v", err)
	return appErr.Code
}

func (h *harness) balance() int64 {
	h.t.Helper()
	owner := walletEntity.LedgerOwner{
		Type: walletEntity.OwnerTypeAccount,
		ID:   testAccount,
	}
	balance, err := h.ledger.Balance(context.Background(), owner)
	require.NoError(h.t, err)
	return balance
}
