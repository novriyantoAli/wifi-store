// Package provisioning is part of the provider marketplace (wifi-2): one
// encrypted hotspot credential per Order, the gRPC and pull adapters that
// deliver it, the retry schedule inside the configured window, and the
// acknowledgement surface a Provider uses to report what it applied.
package provisioning

import (
	"vibe-ddd-golang/internal/application/provisioning/handler"
	"vibe-ddd-golang/internal/application/provisioning/repository"
	"vibe-ddd-golang/internal/application/provisioning/service"

	"go.uber.org/fx"
)

// Module provides the provisioning domain's dependencies. The ResultSink it
// consumes is provided by order.Module, so this package never imports `order`.
var Module = fx.Options(
	fx.Provide(
		repository.NewCredentialRepository,
		service.NewGRPCAdapter,
		service.NewPullAdapter,
		service.NewAdapterSet,
		service.NewProviderGateway,
		service.NewProvisioningService,
		handler.NewProvisioningHandler,
	),
	fx.Invoke(service.RegisterScheduler),
)
