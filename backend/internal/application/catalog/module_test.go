package catalog_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/catalog"
	"vibe-ddd-golang/internal/application/catalog/handler"
	"vibe-ddd-golang/internal/application/catalog/service"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// TestModule_BuildsGraph catches fx wiring errors that compile fine: a service
// parameter the module never binds fails here, not only in the booted API. The
// catalog is the domain where that matters most, because NewProviderGateway exists
// only to bind the provider repository to the narrower interface the service
// asks for.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		catalog.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() *config.Config { return &config.Config{} },
			func() providerRepository.ProviderRepository {
				return new(testutil.MockProviderRepository)
			},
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
		fx.Invoke(func(service.CatalogService, *handler.CatalogHandler) {}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
