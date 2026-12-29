package wallet_test

import (
	"context"
	"testing"

	userRepository "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/application/wallet"
	"vibe-ddd-golang/internal/application/wallet/handler"
	"vibe-ddd-golang/internal/application/wallet/service"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// TestModule_BuildsGraph catches fx wiring errors that compile fine: a service
// parameter the module never binds fails here, not only in the booted API.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		wallet.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() *config.Config { return &config.Config{} },
			func() userRepository.UserRepository { return new(testutil.MockUserRepository) },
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
		fx.Invoke(func(service.WalletService, *handler.WalletHandler) {}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
