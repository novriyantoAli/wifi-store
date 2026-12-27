package service

import (
	"context"

	"vibe-ddd-golang/internal/application/order/repository"
	settlementService "vibe-ddd-golang/internal/application/settlement/service"
)

// pendingGateway answers the settlement domain's pending figure. Orders own the
// price snapshot that has not been earned yet, so settlement asks through this
// port instead of importing order (design.md dependency direction).
type pendingGateway struct {
	repo repository.OrderRepository
}

func (g pendingGateway) PendingBasePrice(ctx context.Context, providerID uint) (int64, error) {
	return g.repo.SumPendingBasePrice(ctx, providerID)
}

// NewPendingGateway binds the order repository to settlement's port.
func NewPendingGateway(repo repository.OrderRepository) settlementService.PendingGateway {
	return pendingGateway{repo: repo}
}
