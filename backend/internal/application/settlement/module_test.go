package settlement_test

import (
	"context"
	"testing"

	providerService "vibe-ddd-golang/internal/application/provider/service"
	"vibe-ddd-golang/internal/application/settlement"
	"vibe-ddd-golang/internal/application/settlement/handler"
	"vibe-ddd-golang/internal/application/settlement/service"
	walletRepository "vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type stubPending struct{}

func (stubPending) PendingBasePrice(context.Context, uint) (int64, error) { return 0, nil }

type stubGate struct{}

func (stubGate) AssertWithdrawable(context.Context, uint) error { return nil }

// TestModule_BuildsGraph catches fx wiring errors that compile fine: a service
// parameter the module never binds fails here, not only in the booted API. Both
// consumer-defined ports and the provider-facing balance port are invoked, so a
// moved binding breaks here.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		settlement.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() *config.Config { return &config.Config{} },
			func() database.Transactor { return testutil.PassthroughTransactor{} },
			func() service.PendingGateway { return stubPending{} },
			func() service.ProviderGate { return stubGate{} },
			walletRepository.NewLedgerRepository,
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
		fx.Invoke(func(
			service.SettlementService, *handler.SettlementHandler,
			providerService.BalanceGateway,
		) {
		}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
