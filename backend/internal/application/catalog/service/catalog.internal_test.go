package service

import (
	"testing"

	"vibe-ddd-golang/internal/application/catalog/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/response"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The state matrix is a table, so it is tested as one: every current state against
// every requested state, including the two moves the lifecycle does not have and a
// state that should never reach it.
func TestCanTransition_IsTheWholeMatrix(t *testing.T) {
	allowed := map[[2]entity.ProductStatus]bool{
		{entity.ProductStatusDraft, entity.ProductStatusPublished}:     true,
		{entity.ProductStatusPublished, entity.ProductStatusPublished}: true,
		{entity.ProductStatusPublished, entity.ProductStatusArchived}:  true,
		{entity.ProductStatusArchived, entity.ProductStatusArchived}:   true,
	}
	states := []entity.ProductStatus{
		entity.ProductStatusDraft, entity.ProductStatusPublished, entity.ProductStatusArchived,
		entity.ProductStatus("corrupt"),
	}

	for _, from := range states {
		for _, to := range states {
			assert.Equal(t, allowed[[2]entity.ProductStatus{from, to}], canTransition(from, to),
				"%s -> %s", from, to)
		}
	}
}

// resolveStatus refuses the state values the contract does not offer, and refuses
// to resurrect an archived Product, using the contract's own code for both.
func TestResolveStatus_RefusesTheValuesTheContractDoesNotOffer(t *testing.T) {
	approved := &providerEntity.Provider{Status: providerEntity.ProviderStatusApproved}

	for _, requested := range []string{"draft", "deleted", ""} {
		status, err := resolveStatus(entity.ProductStatusDraft, requested, approved)
		require.Error(t, err, requested)
		assertCodeIs(t, err, enum.CodeInvalidPayload)
		assert.Empty(t, status)
	}

	status, err := resolveStatus(entity.ProductStatusArchived, "published", approved)
	require.Error(t, err)
	assertCodeIs(t, err, enum.CodeInvalidPayload)
	assert.Empty(t, status)

	// Publication needs an approved Provider; the same request succeeds once it is.
	pending := &providerEntity.Provider{Status: providerEntity.ProviderStatusPending}
	_, err = resolveStatus(entity.ProductStatusDraft, "published", pending)
	assertCodeIs(t, err, enum.CodeForbidden)

	status, err = resolveStatus(entity.ProductStatusDraft, "published", approved)
	require.NoError(t, err)
	assert.Equal(t, entity.ProductStatusPublished, status)
}

func assertCodeIs(t *testing.T, err error, code enum.ResultCode) {
	t.Helper()
	appErr, ok := response.As(err)
	require.True(t, ok)
	assert.Equal(t, code, appErr.Code)
}
