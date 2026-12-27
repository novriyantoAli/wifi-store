package service

import (
	"context"

	providerDto "vibe-ddd-golang/internal/application/provider/dto"
	providerService "vibe-ddd-golang/internal/application/provider/service"
)

// withdrawableGate is the settlement-facing side of the withdrawal policy. The
// rule itself lives in the provider service (and on the aggregate predicate), so
// settlement asks here instead of re-reading the Provider and re-deciding what
// `approved` and `settlement_frozen` mean.
type withdrawableGate struct {
	svc providerService.ProviderService
}

func (g withdrawableGate) AssertWithdrawable(ctx context.Context, providerID uint) error {
	return g.svc.AssertWithdrawable(ctx, providerID)
}

// NewWithdrawableGate binds the provider service to settlement's port.
func NewWithdrawableGate(svc providerService.ProviderService) ProviderGate {
	return withdrawableGate{svc: svc}
}

// providerBalanceGateway fills the ProviderBalance `API-PROV-005` embeds. The
// derivation stays in the settlement service; this adapter only narrows it to the
// shape the provider domain publishes, so the two balance surfaces cannot
// disagree.
type providerBalanceGateway struct {
	svc SettlementService
}

func (g providerBalanceGateway) ProviderBalance(
	ctx context.Context, providerID uint,
) (*providerDto.ProviderBalance, error) {
	balance, err := g.svc.Balance(ctx, providerID)
	if err != nil {
		return nil, err
	}
	return &providerDto.ProviderBalance{
		Available: balance.Available,
		Pending:   balance.Pending,
		Held:      balance.Held,
		Claimed:   balance.Claimed,
		Currency:  balance.Currency,
	}, nil
}

// NewProviderBalanceGateway binds the settlement read to provider's port.
func NewProviderBalanceGateway(svc SettlementService) providerService.BalanceGateway {
	return providerBalanceGateway{svc: svc}
}
