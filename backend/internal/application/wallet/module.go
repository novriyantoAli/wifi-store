// Package wallet owns the marketplace ledger (wifi-2): one append-only table for
// Account Wallets and Provider Balances, a derived balance, and the checkout
// debit other domains call into.
package wallet

import (
	"vibe-ddd-golang/internal/application/wallet/handler"
	"vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/application/wallet/service"

	"go.uber.org/fx"
)

// Module provides the wallet domain's dependencies.
var Module = fx.Options(
	fx.Provide(
		repository.NewLedgerRepository,
		repository.NewTopUpRepository,
		repository.NewAdjustmentRepository,
		service.NewTripayClient,
		service.NewAccountGateway,
		service.NewWalletService,
		handler.NewWalletHandler,
	),
)
