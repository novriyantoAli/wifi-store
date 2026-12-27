package service_test

import (
	"context"
	"testing"

	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provisioning/dto"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	storeService "vibe-ddd-golang/internal/application/store/service"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AC-ORDER-015: the credential is returned to the session that paid and never to
// another session.
func TestSessionStatus_CredentialOnlyForOwningSession(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeApplied, "")
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	credential := h.credential(res.Order.ID)

	owning, err := h.gateway.ViewForSession(context.Background(), testSessionID)
	require.NoError(t, err)
	require.NotNil(t, owning)
	require.NotNil(t, owning.Credential)
	assert.Equal(t, credential.Username, owning.Credential.Username)
	assert.Equal(t, orderEntity.OrderStatusActive.String(), owning.Status)

	another, err := h.gateway.ViewForSession(context.Background(), "cs_someone_else")
	require.ErrorIs(t, err, storeService.ErrNoOrder)
	assert.Nil(t, another, "another session's read must not resolve this Order")
}

// AC-ORDER-017: no password before the Order is active.
func TestSessionStatus_NoCredentialBeforeActive(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)

	before, err := h.gateway.ViewForSession(context.Background(), testSessionID)
	require.NoError(t, err)
	require.NotNil(t, before)
	assert.Equal(t, orderEntity.OrderStatusProvisioning.String(), before.Status)
	assert.Nil(t, before.Credential)

	credential := h.credential(res.Order.ID)
	_, err = h.acknowledge(dto.AcknowledgeItem{
		OrderID: res.Order.ID, Username: credential.Username, Result: dto.ResultApplied,
	})
	require.NoError(t, err)

	after, err := h.gateway.ViewForSession(context.Background(), testSessionID)
	require.NoError(t, err)
	require.NotNil(t, after.Credential)
	assert.Equal(t, credential.Username, after.Credential.Username)
}

// AC-ORDER-018: an expired Order renders expired and hands over no credential;
// the credential row stays because the marketplace revokes nothing on the router.
func TestOrder_ExpiresAfterActivePeriod(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeApplied, "")
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID

	_, moved, err := h.orders.MoveProvisioning(context.Background(), orderID,
		[]orderEntity.OrderStatus{orderEntity.OrderStatusActive},
		orderEntity.OrderStatusExpired, "", h.now())
	require.NoError(t, err)
	require.True(t, moved)

	view, err := h.gateway.ViewForSession(context.Background(), testSessionID)
	require.NoError(t, err)
	require.NotNil(t, view)
	assert.Equal(t, orderEntity.OrderStatusExpired.String(), view.Status)
	assert.Nil(t, view.Credential)

	credential := h.credential(orderID)
	assert.NotNil(t, credential.AcknowledgedAt,
		"expiry is informational: the stored credential is not rewritten")
	assert.NotNil(t, credential)
}

// AC-ORDER-016: a re-bind rewrites the one credential's device binding with the
// same username and password, and the pull document stops serving the old MAC.
func TestRebind_UpdatesCredentialBinding(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	before := h.credential(orderID)

	const newMAC = "11:22:33:44:55:66"
	_, err := h.prov.Rebind(context.Background(), orderID, newMAC)
	require.NoError(t, err)

	after := h.credential(orderID)
	assert.Equal(t, newMAC, after.BoundMAC)
	assert.Equal(t, before.Username, after.Username)
	assert.Equal(t, before.PasswordCiphertext, after.PasswordCiphertext)

	document, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	assert.Contains(t, document.Body, `"`+newMAC+`"`)
	assert.NotContains(t, document.Body, `"`+testMAC+`"`)
	assert.Contains(t, document.Body, before.Username)
}

// AC-ORDER-016 after the router has answered: a pull credential is reopened so the
// next document serves the new binding with the same password, and the previous
// MAC stops being served.
func TestRebind_ReopensAnAnsweredPullCredential(t *testing.T) {
	h := newHarness(t)
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	answered := h.credential(orderID)
	_, err := h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: answered.Username, Result: dto.ResultApplied,
	})
	require.NoError(t, err)
	require.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)

	document, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	require.NotContains(t, document.Body, answered.Username,
		"an answered credential is not served again until it is reopened")

	const newMAC = "11:22:33:44:55:66"
	deliver, err := h.prov.Rebind(context.Background(), orderID, newMAC)
	require.NoError(t, err)
	assert.False(t, deliver, "a pull document carries the new binding; nothing is dispatched")

	reopened := h.credential(orderID)
	assert.Nil(t, reopened.AcknowledgedAt)
	assert.Equal(t, newMAC, reopened.BoundMAC)
	assert.Equal(t, answered.PasswordCiphertext, reopened.PasswordCiphertext)

	after, err := h.pullScript(dto.FormatRSC)
	require.NoError(t, err)
	assert.Contains(t, after.Body, `"`+newMAC+`"`)
	assert.NotContains(t, after.Body, `"`+testMAC+`"`)
	assert.Contains(t, after.Body, answered.Username)

	_, err = h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: answered.Username, Result: dto.ResultApplied,
	})
	require.NoError(t, err)
	assert.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)
}

// AC-ORDER-016's gRPC half: the re-bind is upserted through the adapter with the
// same credential pair and the new address.
func TestRebind_ReDispatchesTheNewBinding(t *testing.T) {
	h := newHarness(t)
	h.adapter.answer(provisioningService.OutcomeApplied, "")
	h.credit(10000)
	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	first := h.adapter.recorded()
	require.Len(t, first, 1)

	const newMAC = "11:22:33:44:55:66"
	deliver, err := h.prov.Rebind(context.Background(), orderID, newMAC)
	require.NoError(t, err)
	require.True(t, deliver)
	require.NoError(t, h.prov.Dispatch(context.Background(), orderID))

	calls := h.adapter.recorded()
	require.Len(t, calls, 2)
	assert.Equal(t, newMAC, calls[1].BoundMAC)
	assert.Equal(t, first[0].Username, calls[1].Username)
	assert.Equal(t, first[0].Password, calls[1].Password)
	assert.Equal(t, orderEntity.OrderStatusActive, h.order(orderID).Status)
}
