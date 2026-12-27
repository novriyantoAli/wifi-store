package provisioning_test

import (
	"context"
	"testing"

	providerService "vibe-ddd-golang/internal/application/provider/service"
	"vibe-ddd-golang/internal/application/provisioning"
	provisioningHandler "vibe-ddd-golang/internal/application/provisioning/handler"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	"vibe-ddd-golang/internal/config"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/rabbitmq"
	"vibe-ddd-golang/internal/pkg/redis"
	"vibe-ddd-golang/internal/pkg/secretbox"
	"vibe-ddd-golang/internal/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

// sinkStub is the order.Module side of the ResultSink port; this graph test names
// the binding, not a behaviour.
type sinkStub struct{}

func (sinkStub) Awaiting(context.Context, provisioningService.Outcome) error { return nil }
func (sinkStub) Applied(context.Context, provisioningService.Outcome) error  { return nil }
func (sinkStub) Rejected(context.Context, provisioningService.Outcome) error { return nil }
func (sinkStub) RetriesExhausted(context.Context, uint) error                { return nil }

// TestModule_BuildsGraph catches the wiring error the module exists to prevent:
// provisioning consumes ResultSink, which order.Module provides in the real
// graph, and never imports order to get it.
func TestModule_BuildsGraph(t *testing.T) {
	app := fx.New(
		provisioning.Module,
		fx.Provide(
			func() *zap.Logger { return testutil.NewSilentLogger() },
			func() *config.Config { return &config.Config{} },
			func() database.Transactor { return testutil.PassthroughTransactor{} },
			func() *secretbox.Box {
				box, err := secretbox.New("test-credential-key-with-enough-length")
				if err != nil {
					t.Fatal(err)
				}
				return box
			},
			func() providerService.ProviderService { return new(testutil.MockProviderService) },
			func() provisioningService.ResultSink { return sinkStub{} },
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
			provisioningService.ProvisioningService, *provisioningHandler.ProvisioningHandler,
		) {
		}),
		fx.NopLogger,
	)

	require.NoError(t, app.Err())
}
