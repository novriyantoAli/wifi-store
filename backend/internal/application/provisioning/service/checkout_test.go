package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	provisioningEntity "vibe-ddd-golang/internal/application/provisioning/entity"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AC-ORDER-006: exactly one credential exists before any dispatch, and its
// password is stored sealed rather than as the plaintext the adapter received.
func TestCheckout_CredentialStoredEncrypted(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeApplied, "")
	h.credit(10000)

	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID

	calls := h.adapter.recorded()
	require.Len(t, calls, 1)
	credential := h.credential(orderID)
	assert.Equal(t, int64(1), h.credentialCount())
	assert.Equal(t, calls[0].Username, credential.Username)
	assert.NotEqual(t, calls[0].Password, credential.PasswordCiphertext)
	assert.NotContains(t, credential.PasswordCiphertext, calls[0].Password)

	opened, err := h.box.Open(credential.PasswordCiphertext, fmt.Sprint(orderID))
	require.NoError(t, err)
	assert.Equal(t, calls[0].Password, opened)
	assert.Equal(t, testMAC, credential.BoundMAC)
	assert.Equal(t, "10mbps", credential.ProfileRef)
}

// AC-ORDER-007: a gRPC Provider accepts synchronously, so checkout answers
// active and no retry is scheduled.
func TestCheckout_GrpcAdapterReturnsActive(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeApplied, "")
	h.credit(10000)

	res := h.mustCheckout(testSessionID)

	assert.Equal(t, orderEntity.OrderStatusActive.String(), res.Order.Status)
	stored := h.order(res.Order.ID)
	assert.Equal(t, orderEntity.OrderStatusActive, stored.Status)
	credential := h.credential(res.Order.ID)
	assert.NotNil(t, credential.AcknowledgedAt)
	assert.Nil(t, credential.NextAttemptAt)
	assert.Equal(t, int64(1), h.credentialCount())
}

// AC-ORDER-008: a pull Provider is asynchronous, so the Order is provisioning
// with no adapter call and the page is expected to poll.
func TestCheckout_PullAdapterReturnsProvisioning(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)

	res := h.mustCheckout(testSessionID)

	assert.Equal(t, orderEntity.OrderStatusProvisioning.String(), res.Order.Status)
	stored := h.order(res.Order.ID)
	assert.Equal(t, orderEntity.OrderStatusProvisioning, stored.Status)
	assert.Empty(t, h.adapter.recorded(), "the pull adapter must not dispatch over the network")
	credential := h.credential(res.Order.ID)
	assert.Nil(t, credential.AcknowledgedAt)
	assert.Nil(t, credential.NextAttemptAt)
}

// AC-ORDER-009: a retried dispatch sends the pair already stored, and the Order
// still has exactly one credential.
func TestProvisioning_RetryReusesCredential(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeUnavailable, "connection refused")
	h.credit(10000)

	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	first := h.adapter.recorded()
	require.Len(t, first, 1)

	h.makeRetryDue(orderID)
	h.adapter.answer(provisioningService.OutcomeApplied, "")
	require.NoError(t, h.prov.RetryDue(context.Background(), time.Now().UTC()))

	calls := h.adapter.recorded()
	require.Len(t, calls, 2)
	assert.Equal(t, first[0].Username, calls[1].Username)
	assert.Equal(t, first[0].Password, calls[1].Password)
	assert.Equal(t, int64(1), h.credentialCount())
	assert.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)
}

// A failure between the payment commit and the first dispatch still answers the
// paid Order, never a 5xx: the contract's accepted response is the stored status.
func TestCheckout_ProvisioningFailureAnswersThePaidOrder(t *testing.T) {
	h := newHarness(t)
	h.adapter.fail(errors.New("adapter could not be reached"))
	h.credit(10000)

	res := h.mustCheckout(testSessionID)

	assert.Equal(t, orderEntity.OrderStatusPaid.String(), res.Order.Status)
	assert.Equal(t, orderEntity.OrderStatusPaid, h.order(res.Order.ID).Status)
	assert.Equal(t, int64(1), h.credentialCount())
	assert.Equal(t, int64(0), h.refundCount(res.Order.ID))
}

// AC-ORDER-011: an unreachable Provider leaves the Order provisioning, schedules
// a retry, and never refunds the Wallet.
func TestProvisioning_TimeoutKeepsOrderProvisioning(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeUnavailable, "i/o timeout")
	h.credit(10000)

	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID

	assert.Equal(t, orderEntity.OrderStatusProvisioning, h.order(orderID).Status)
	assert.Equal(t, int64(0), h.refundCount(orderID))
	credential := h.credential(orderID)
	assert.Equal(t, 1, credential.Attempts)
	assert.NotNil(t, credential.NextAttemptAt)
	assert.NotEmpty(t, credential.LastError)
}

// AC-ORDER-012: once the retry window is spent the Order goes to manual review
// with no money movement.
func TestProvisioning_RetryWindowExhausted(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeUnavailable, "i/o timeout")
	h.credit(10000)

	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	require.NoError(t, h.db.Model(&provisioningEntity.Credential{}).
		Where("order_id = ?", orderID).
		Updates(map[string]any{
			"created_at":      time.Now().UTC().Add(-h.cfg.Marketplace.ProvisioningRetryWindow - time.Hour),
			"next_attempt_at": time.Now().UTC().Add(-time.Minute),
		}).Error)

	require.NoError(t, h.prov.RetryDue(context.Background(), time.Now().UTC()))

	assert.Equal(t, orderEntity.OrderStatusManualReview, h.order(orderID).Status)
	assert.Equal(t, int64(0), h.refundCount(orderID))
	credential := h.credential(orderID)
	assert.NotNil(t, credential.ExhaustedAt)
	assert.Nil(t, credential.AcknowledgedAt)
}

// makeRetryDue moves a credential's next attempt into the past so one RetryDue
// call performs the retry without waiting for the configured interval.
func (h *harness) makeRetryDue(orderID uint) {
	h.t.Helper()
	require.NoError(h.t, h.db.Model(&provisioningEntity.Credential{}).
		Where("order_id = ?", orderID).
		Update("next_attempt_at", time.Now().UTC().Add(-time.Second)).Error)
}

// refundEntries counts the Wallet's refund rows for one Order, which is how the
// "once" half of AC-ORDER-010 is observed.
func (h *harness) refundEntries(orderID uint) []walletEntity.LedgerEntry {
	h.t.Helper()
	var entries []walletEntity.LedgerEntry
	require.NoError(h.t, h.db.Where("reference_type = ? AND reference_id = ? AND kind = ?",
		walletEntity.ReferenceTypeOrder, orderID, walletEntity.KindRefund).
		Find(&entries).Error)
	return entries
}
