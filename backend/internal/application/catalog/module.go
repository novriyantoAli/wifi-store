// Package catalog is the marketplace product catalog (wifi-2): Provider-declared
// Products, the one visible price, and the public Storefront projection.
package catalog

import (
	"vibe-ddd-golang/internal/application/catalog/handler"
	"vibe-ddd-golang/internal/application/catalog/repository"
	"vibe-ddd-golang/internal/application/catalog/service"

	"go.uber.org/fx"
)

// Module provides the catalog domain's dependencies.
var Module = fx.Options(
	fx.Provide(
		repository.NewCatalogRepository,
		service.NewProviderGateway,
		service.NewCatalogService,
		handler.NewCatalogHandler,
	),
)
