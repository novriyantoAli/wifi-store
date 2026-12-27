package provider

import (
	"context"

	"vibe-ddd-golang/internal/application/provider/service"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
)

// withdrawableGate is the settlement-facing side of the withdrawal policy. The
// rule itself lives in the provider service (and on the aggregate predicate), so
// the settlement domain asks here instead of re-reading the Provider and
// re-deciding what `approved` and `settlement_frozen` mean.
type withdrawableGate struct {
	svc service.ProviderService
}

func (g withdrawableGate) AssertWithdrawable(ctx context.Context, providerID uint) error {
	return g.svc.AssertWithdrawable(ctx, providerID)
}

// NewWithdrawableGate binds the settlement port for the fx graph.
func NewWithdrawableGate(svc service.ProviderService) settlementService.ProviderGate {
	return withdrawableGate{svc: svc}
}
