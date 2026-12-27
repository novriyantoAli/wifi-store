package service

import (
	"context"
	"errors"

	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/repository"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
	storeService "vibe-ddd-golang/internal/application/store/service"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"
)

// storeOrderGateway is the order.Module side of store's consumer-defined port.
// The status rule the portal reads — a credential is shown only while the Order
// is active and only to the session that owns it — lives here, beside the Order
// status, so store maps a view and decides nothing (AC-ORDER-015, AC-ORDER-017,
// AC-ORDER-018).
type storeOrderGateway struct {
	repo         repository.OrderRepository
	catalog      CatalogGateway
	provisioning ProvisioningGateway
}

// NewStoreOrderGateway binds the implementation for the fx graph.
func NewStoreOrderGateway(
	repo repository.OrderRepository,
	catalog CatalogGateway,
	provisioning ProvisioningGateway,
) storeService.OrderGateway {
	return &storeOrderGateway{repo: repo, catalog: catalog, provisioning: provisioning}
}

func (g *storeOrderGateway) ViewForSession(
	ctx context.Context, sessionID string,
) (*storeService.OrderView, error) {
	order, err := g.repo.GetLatestByCaptiveSessionID(ctx, sessionID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, storeService.ErrNoOrder
		}
		return nil, response.NewInternalServerException("failed to read order").WithCause(err)
	}

	quote, err := g.catalog.Price(ctx, order.ProductID)
	if err != nil {
		return nil, err
	}

	view := &storeService.OrderView{
		ID:           order.ID,
		Status:       order.Status.String(),
		ProductID:    order.ProductID,
		ProductName:  quote.ProductName,
		ProviderKey:  quote.ProviderKey,
		ProviderName: quote.ProviderName,
	}
	if order.Status != entity.OrderStatusActive {
		// expired, provisioning, paid, rejected, canceled, and manual_review all
		// render without a credential (AC-ORDER-017, AC-ORDER-018).
		return view, nil
	}

	credential, err := g.provisioning.Credential(ctx, order.ID)
	if err != nil && !errors.Is(err, provisioningService.ErrNoCredential) {
		return nil, err
	}
	if credential != nil {
		view.Credential = &storeService.CredentialView{
			Username: credential.Username,
			Password: credential.Password,
		}
	}
	return view, nil
}

func (g *storeOrderGateway) BindCredential(
	ctx context.Context, sessionID, mac string,
) (bool, error) {
	order, err := g.repo.GetLatestByCaptiveSessionID(ctx, sessionID)
	if err != nil {
		if database.IsNotFound(err) {
			return false, nil
		}
		return false, response.NewInternalServerException("failed to read order").WithCause(err)
	}
	switch order.Status {
	case entity.OrderStatusPaid, entity.OrderStatusProvisioning,
		entity.OrderStatusActive, entity.OrderStatusManualReview:
		return g.provisioning.Rebind(ctx, order.ID, mac)
	default:
		// A terminal Order's credential is not a live binding.
		return false, nil
	}
}

func (g *storeOrderGateway) DeliverCredential(ctx context.Context, sessionID string) error {
	order, err := g.repo.GetLatestByCaptiveSessionID(ctx, sessionID)
	if err != nil {
		if database.IsNotFound(err) {
			return nil
		}
		return response.NewInternalServerException("failed to read order").WithCause(err)
	}
	return g.provisioning.Dispatch(ctx, order.ID)
}
