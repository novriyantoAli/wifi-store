package store_test

import (
	"context"
	"testing"

	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/application/store"
	"vibe-ddd-golang/internal/application/store/handler"
	"vibe-ddd-golang/internal/application/store/service"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// TestStoreModule_BuildsGraph catches fx wiring errors that compile fine: the
// service asks for ProviderLookup, which NewProviderLookup is the only binding for,
// so a module that forgets it fails here instead of in the booted API.
// stubOrderGateway is the order.Module side of store's port: the composition test
// needs a binding, not a behaviour.
type stubOrderGateway struct{}

func (stubOrderGateway) ViewForSession(
	context.Context, string,
) (*service.OrderView, error) {
	return nil, nil
}

func (stubOrderGateway) BindCredential(context.Context, string, string) (bool, error) {
	return false, nil
}

func (stubOrderGateway) DeliverCredential(context.Context, string) error { return nil }

func TestStoreModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		store.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() *config.Config { return &config.Config{} },
			func() providerRepository.ProviderRepository {
				return new(testutil.MockProviderRepository)
			},
			func() service.OrderGateway { return stubOrderGateway{} },
			func() database.Transactor { return testutil.PassthroughTransactor{} },
			fx.Annotate(
				func() context.Context { return context.Background() },
				fx.ResultTags(`name:"app_context"`),
			),
			fx.Annotate(
				func() *database.Database { return nil },
				fx.ResultTags(`name:"main_db"`),
			),
			func() *redis.Client { return nil },
			func() *rabbitmq.ConnectionManager { return nil },
			func() *rabbitmq.Publisher { return nil },
		),
		fx.Invoke(func(service.StoreService, *handler.StoreHandler) {}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
