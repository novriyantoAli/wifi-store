// Package order owns the checkout and cancellation writes (wifi-2): one paid
// Order per captured captive session, its price snapshot, and its append-only
// timeline. Checkout and cancellation join the Wallet move in one transaction.
package order

import (
	"vibe-ddd-golang/internal/application/order/handler"
	"vibe-ddd-golang/internal/application/order/repository"
	"vibe-ddd-golang/internal/application/order/service"

	"go.uber.org/fx"
)

// Module provides the order domain's dependencies.
var Module = fx.Options(
	fx.Provide(
		repository.NewOrderRepository,
		service.NewWalletGateway,
		service.NewCatalogGateway,
		service.NewProviderGateway,
		service.NewSessionGateway,
		service.NewProvisioningGateway,
		service.NewAccountGateway,
		service.NewResultSink,
		service.NewStoreOrderGateway,
		service.NewOrderService,
		service.NewPendingGateway,
		handler.NewOrderHandler,
	),
)
