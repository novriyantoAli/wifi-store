package service

import (
	"context"

	providerDto "vibe-ddd-golang/internal/application/provider/dto"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	providerService "vibe-ddd-golang/internal/application/provider/service"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"
)

// withdrawableGate is the settlement-facing side of the withdrawal policy. The
// rule itself is the aggregate's `Withdrawable` predicate, so this adapter only
// reads the Provider and maps the answer; it does not re-decide what `approved`
// and `settlement_frozen` mean. It depends on the Provider repository rather than
// the Provider service because the service embeds this settlement's balance read,
// and the two services would otherwise be constructed in a cycle.
type withdrawableGate struct {
	repo providerRepository.ProviderRepository
}

func (g withdrawableGate) AssertWithdrawable(ctx context.Context, providerID uint) error {
	provider, err := g.repo.GetByID(ctx, providerID)
	if err != nil {
		if database.IsNotFound(err) {
			return response.NewSettlementBlockedException("settlement is blocked")
		}
		return response.NewInternalServerException("failed to read provider").WithCause(err)
	}
	if !provider.Withdrawable() {
		return response.NewSettlementBlockedException("settlement is blocked")
	}
	return nil
}

// NewWithdrawableGate binds the Provider repository to settlement's port.
func NewWithdrawableGate(repo providerRepository.ProviderRepository) ProviderGate {
	return withdrawableGate{repo: repo}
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
