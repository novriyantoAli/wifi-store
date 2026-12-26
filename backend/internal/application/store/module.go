// Package store is the marketplace captive session (wifi-2): the row an
// unauthenticated portal page carries through checkout, the Portal Runtime its
// User-Agent classifies as, and the re-bind budget that keeps a paid Order usable
// when the device's address changes.
package store

import (
	"vibe-ddd-golang/internal/application/store/handler"
	"vibe-ddd-golang/internal/application/store/repository"
	"vibe-ddd-golang/internal/application/store/service"

	"go.uber.org/fx"
)

// Module provides the store domain's dependencies.
var Module = fx.Options(
	fx.Provide(
		repository.NewCaptiveSessionRepository,
		service.NewProviderLookup,
		service.NewStoreService,
		handler.NewStoreHandler,
	),
)
