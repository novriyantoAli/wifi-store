package api

import (
	"vibe-ddd-golang/internal/application/auth"
	"vibe-ddd-golang/internal/application/catalog"
	"vibe-ddd-golang/internal/application/order"
	"vibe-ddd-golang/internal/application/payment"
	"vibe-ddd-golang/internal/application/provider"
	"vibe-ddd-golang/internal/application/provisioning"
	"vibe-ddd-golang/internal/application/settlement"
	"vibe-ddd-golang/internal/application/store"
	"vibe-ddd-golang/internal/application/user"
	"vibe-ddd-golang/internal/application/wallet"

	"go.uber.org/fx"
)

var Module = fx.Options(
	// Example/reference domains.
	auth.Module,
	user.Module,
	payment.Module,

	// Provider marketplace (wifi-2). Modules are registered here as placeholders
	// before their domains land, so composition stays in one file: provider,
	// catalog, wallet, store, order, provisioning, and settlement. order.Module
	// will provide the provisioning.ResultSink implementation, so provisioning
	// never imports order.
	provider.Module,
	catalog.Module,
	wallet.Module,
	store.Module,
	order.Module,
	provisioning.Module,
	settlement.Module,

	// API api
	fx.Provide(NewServer),
)
