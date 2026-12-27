package service_test

import (
	"context"
	"fmt"
	"testing"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/application/provisioning/dto"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// AC-ORDER-020: no Order, Wallet, or Provisioning log line carries a credential
// password or a Provider adapter secret. The test runs the whole path — checkout,
// the unavailable retry, the pull fetch, and the acknowledgement — against an
// observed logger and searches what was actually written.
func TestLogs_CarryNoCredentialOrAdapterSecret(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	h := newHarnessWith(t, zap.New(core))
	h.setKind(providerEntity.AdapterKindPull)
	h.credit(20000)

	res := h.mustCheckout(testSessionID)
	orderID := res.Order.ID
	credential := h.credential(orderID)
	password, err := h.box.Open(credential.PasswordCiphertext, fmt.Sprint(orderID))
	require.NoError(t, err)

	h.setKind(providerEntity.AdapterKindGRPC)
	h.adapter.answer(provisioningService.OutcomeUnavailable, "i/o timeout")
	retried := h.mustCheckout(testSessionID)
	h.makeRetryDue(retried.Order.ID)
	require.NoError(t, h.prov.RetryDue(context.Background(), h.now()))

	_, err = h.acknowledge(dto.AcknowledgeItem{
		OrderID: orderID, Username: credential.Username, Result: dto.ResultApplied,
	})
	require.NoError(t, err)
	_, err = h.pullScript(dto.FormatRSC)
	require.NoError(t, err)

	h.requireNoSecretInLogs(t, logs.All(), password, credential.PasswordCiphertext)
}

// requireNoSecretInLogs joins every observed entry's message and fields and
// asserts none contains any value named in secrets.
func (h *harness) requireNoSecretInLogs(
	t *testing.T, entries []observer.LoggedEntry, password, ciphertext string,
) {
	t.Helper()
	for _, entry := range entries {
		text := entry.Message + " " + fmt.Sprint(entry.ContextMap())
		assert.NotContains(t, text, password, "a log line carried the credential password")
		assert.NotContains(t, text, ciphertext, "a log line carried the credential ciphertext")
		assert.NotContains(t, text, testToken, "a log line carried the pull token")
		assert.NotContains(t, text, testPrint, "a log line carried the adapter fingerprint")
	}
	require.NotEmpty(t, entries, "the observed path must have logged something")
}
