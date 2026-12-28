package service_test

import (
	"context"
	"testing"
	"time"

	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	settlementDto "vibe-ddd-golang/internal/application/settlement/dto"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requireCode(t *testing.T, err error, code enum.ResultCode) *response.AppError {
	t.Helper()
	require.Error(t, err)
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, appErr.Code)
	return appErr
}

// AC-SETTLE-001: the acknowledgement path credits the Provider with the Order's
// base price. The margin between base and final never becomes Provider money, so
// the balance and the one entry both report 5000, not the 6500 the customer paid.
func TestProviderBalance_CreditsBasePriceOnly(t *testing.T) {
	h := newHarness(t, 0)
	order := h.paidOrder(testBasePrice, testFinalPrice)

	h.accepted(order)

	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Equal(t, int64(testBasePrice), balance.Available)
	assert.Zero(t, balance.Held)
	assert.Zero(t, balance.Pending)
	assert.Equal(t, "IDR", balance.Currency)
	require.Len(t, balance.Entries, 1)
	assert.Equal(t, "earning", balance.Entries[0].Kind)
	assert.Equal(t, int64(testBasePrice), balance.Entries[0].Amount)
	assert.Equal(t, order.ID, balance.Entries[0].OrderID)
	assert.NotEqual(t, int64(testFinalPrice), balance.Available)

	// The ledger is the source: the total is exactly the one base-price entry.
	assert.Equal(t, int64(testBasePrice), h.balance())
}

// AC-SETTLE-002: a paid Order that is still provisioning has no Provider entry;
// it appears as a pending amount instead. The money stays the customer's until
// the Provider accepts.
func TestProviderBalance_PendingUntilAccepted(t *testing.T) {
	h := newHarness(t, 0)
	order := h.paidOrder(testBasePrice, testFinalPrice)
	h.awaiting(order)

	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Equal(t, int64(testBasePrice), balance.Pending)
	assert.Zero(t, balance.Available)
	assert.Empty(t, balance.Entries)
	assert.Zero(t, h.balance())

	// Acceptance is the one event that turns the pending amount into an entry.
	h.accepted(order)
	balance, err = h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Zero(t, balance.Pending)
	assert.Equal(t, int64(testBasePrice), balance.Available)
}

// AC-SETTLE-003: a definitively rejected Order produces no Provider entry, even
// though the customer's Wallet is refunded.
func TestProviderBalance_NoEntryOnRejection(t *testing.T) {
	h := newHarness(t, 0)
	order := h.paidOrder(testBasePrice, testFinalPrice)
	h.debitCheckout(order)

	require.NoError(t, h.sink.Rejected(context.Background(),
		provisioningService.Outcome{OrderID: order.ID, Reason: "profile not found"}))

	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Zero(t, balance.Available)
	assert.Zero(t, balance.Held)
	assert.Zero(t, balance.Pending)
	assert.Empty(t, balance.Entries)
	assert.Zero(t, h.balance())
}

// A reversal pairs with its earning whatever order the ledger returns them in, so
// a reversal that arrives first cannot be counted twice: once as unpaired and again
// netted into its earning. The ledger's unique index keeps it to one reversal per
// Order.
func TestProviderBalance_ReversalPairsRegardlessOfOrder(t *testing.T) {
	h := newHarness(t, testHold)
	h.seedReversal(301, -40000)
	h.seedEarning(301, 100000, time.Now().UTC().Add(testHold))

	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Equal(t, int64(60000), balance.Held,
		"the reversal nets against its held earning, not as available")
	assert.Zero(t, balance.Available)
}

// AC-SETTLE-011: an earning a requested withdrawal already claimed is counted as
// claimed, never as available, so it cannot be withdrawn a second time.
func TestProviderBalance_ClaimedIsNotAvailable(t *testing.T) {
	h := newHarness(t, testHold)
	past := time.Now().UTC().Add(-time.Hour)
	h.seedEarning(101, 100000, past)
	h.seedEarning(102, 50000, past)

	_, err := h.settlement.RequestWithdrawal(
		context.Background(), testProviderID, testAccountID, "withdraw-key-1",
		&settlementDto.WithdrawRequest{Amount: 150000})
	require.NoError(t, err)

	balance, err := h.settlement.Balance(context.Background(), testProviderID)
	require.NoError(t, err)
	assert.Equal(t, int64(150000), balance.Claimed)
	assert.Zero(t, balance.Available, "claimed earnings must leave available")
	assert.Len(t, balance.Entries, 2)
}
