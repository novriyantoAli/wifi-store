// Package provider is the marketplace Provider aggregate (wifi-2, ADR 0006):
// applications, Admin decisions, the two independent switches, and the scoped
// reads other domains use.
package provider

import (
	"vibe-ddd-golang/internal/application/provider/handler"
	"vibe-ddd-golang/internal/application/provider/repository"
	"vibe-ddd-golang/internal/application/provider/service"

	"go.uber.org/fx"
)

// Module provides the provider domain's dependencies.
var Module = fx.Options(
	fx.Provide(
		repository.NewProviderRepository,
		service.NewAccountRepository,
		service.NewProviderService,
		handler.NewProviderHandler,
		NewScopeResolver,
		NewWithdrawableGate,
	),
)
