package provider_test

import (
	"context"
	"testing"

	"vibe-ddd-golang/internal/application/provider"
	"vibe-ddd-golang/internal/application/provider/dto"
	"vibe-ddd-golang/internal/application/provider/handler"
	"vibe-ddd-golang/internal/application/provider/service"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// stubBalanceGateway is the settlement port; the settlement module supplies the
// real implementation in the composed API.
type stubBalanceGateway struct{}

func (stubBalanceGateway) ProviderBalance(
	context.Context, uint,
) (*dto.ProviderBalance, error) {
	return &dto.ProviderBalance{Currency: "IDR"}, nil
}

// TestModule_BuildsGraph catches fx wiring errors that compile fine: a service
// parameter that the module never binds fails here, not only in the booted API.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		provider.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() userRepository.UserRepository { return new(testutil.MockUserRepository) },
			func() database.Transactor { return testutil.PassthroughTransactor{} },
			func() service.BalanceGateway { return stubBalanceGateway{} },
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
