package settlement

import (
	"context"

	providerDto "vibe-ddd-golang/internal/application/provider/dto"
	providerService "vibe-ddd-golang/internal/application/provider/service"
	"vibe-ddd-golang/internal/application/settlement/service"
)

// providerBalanceGateway fills the ProviderBalance `API-PROV-005` embeds. The
// derivation stays in the settlement service; this adapter only narrows it to the
// shape the provider domain publishes, so the two balance surfaces cannot
// disagree.
type providerBalanceGateway struct {
	svc service.SettlementService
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

// NewProviderBalanceGateway binds the provider port for the fx graph.
func NewProviderBalanceGateway(svc service.SettlementService) providerService.BalanceGateway {
	return providerBalanceGateway{svc: svc}
}
