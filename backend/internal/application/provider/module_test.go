package provider_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/provider"
	"vibe-ddd-golang/internal/application/provider/handler"
	"vibe-ddd-golang/internal/application/provider/service"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type passthroughTransactor struct{}

func (passthroughTransactor) Transaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

// TestModule_BuildsGraph catches fx wiring errors that compile fine: a service
// parameter that the module never binds fails here, not only in the booted API.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		provider.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() userRepository.UserRepository { return new(testutil.MockUserRepository) },
			func() database.Transactor { return passthroughTransactor{} },
			func() *config.Config { return &config.Config{} },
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
		fx.Invoke(func(service.ProviderService, *handler.ProviderHandler) {}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
