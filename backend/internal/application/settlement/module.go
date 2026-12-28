// Package settlement is the provider marketplace's money-out domain (wifi-2):
// the derived Provider Balance, the hold and threshold policy, and withdrawals
// an Admin decides. It reads ledger entries and writes no balance (ADR 0004).
package settlement

import (
	"vibe-ddd-golang/internal/application/settlement/handler"
	"vibe-ddd-golang/internal/application/settlement/repository"
	"vibe-ddd-golang/internal/application/settlement/service"

	"go.uber.org/fx"
)

// Module provides the settlement domain's dependencies.
var Module = fx.Options(
	fx.Provide(
		repository.NewWithdrawalRepository,
		service.NewSettlementService,
		service.NewLedgerReader,
		service.NewWithdrawableGate,
		handler.NewSettlementHandler,
		service.NewProviderBalanceGateway,
	),
)
