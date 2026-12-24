package provider_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/provider"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/common/params"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The adapter is the only place that turns a membership row into the Provider id
// ProviderScope publishes, so the row and the answer are checked together.
func TestScopeResolver_ResolvesTheMembershipProvider(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	repo := providerRepository.NewProviderRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
	require.NoError(t, repo.CreateMember(context.Background(), &providerEntity.ProviderMember{
		ProviderID: 42,
		UserID:     7,
	}))

	providerID, err := provider.NewScopeResolver(repo).ProviderIDForUser(context.Background(), 7)

	require.NoError(t, err)
	assert.Equal(t, uint(42), providerID)
}

// AC-PROV-012: no membership row is no scope. The adapter reports it as the
// middleware's sentinel so the request becomes a 403, not a 500.
func TestScopeResolver_MissingMembershipIsNoScope(t *testing.T) {
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))

	repo := providerRepository.NewProviderRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)

	providerID, err := provider.NewScopeResolver(repo).ProviderIDForUser(context.Background(), 7)

	require.ErrorIs(t, err, middleware.ErrNoMembership)
	assert.Zero(t, providerID)
}
