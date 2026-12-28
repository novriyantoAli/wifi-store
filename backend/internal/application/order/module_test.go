package order_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/order"
	"vibe-ddd-golang/internal/application/order/handler"
	"vibe-ddd-golang/internal/application/order/service"

	catalogService "vibe-ddd-golang/internal/application/catalog/service"
	providerService "vibe-ddd-golang/internal/application/provider/service"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	storeService "vibe-ddd-golang/internal/application/store/service"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	walletService "vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/application/wallet/wallettest"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/middleware"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type noMembership struct{}

func (noMembership) ProviderIDForUser(context.Context, uint) (uint, error) {
	return 0, middleware.ErrNoMembership
}

// TestModule_BuildsGraph catches fx wiring errors that compile fine: a service
// parameter the module never binds fails here, not only in the booted API.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		order.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() database.Transactor { return testutil.PassthroughTransactor{} },
			func() catalogService.CatalogService { return new(testutil.MockCatalogService) },
			func() providerService.ProviderService { return new(testutil.MockProviderService) },
			func() storeService.StoreService { return new(testutil.MockStoreService) },
			func() userRepository.UserRepository { return new(testutil.MockUserRepository) },
			func() provisioningService.ProvisioningService {
				return &testutil.MockProvisioningService{}
			},
			func() walletService.WalletService { return new(wallettest.MockWalletService) },
			func() *config.Config { return &config.Config{} },
			func() middleware.ProviderScopeResolver { return noMembership{} },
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
		fx.Invoke(func(service.OrderService, *handler.OrderHandler) {}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
