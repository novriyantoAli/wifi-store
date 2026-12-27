package service

import (
	"context"

	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
)

// ProvisioningGateway is the narrow slice of the provisioning domain checkout,
// cancellation, and the session surfaces call. Order orchestrates; provisioning
// never calls back except through the ResultSink order itself implements
// (design.md dependency direction).
type ProvisioningGateway interface {
	// Prepare writes the one credential an Order ever has, before any dispatch
	// (AC-ORDER-006).
	Prepare(ctx context.Context, input *provisioningService.PrepareInput) error
	// Dispatch attempts delivery through the Provider's adapter.
	Dispatch(ctx context.Context, orderID uint) error
	// Release retires a credential whose Order was canceled before dispatch.
	Release(ctx context.Context, orderID uint) error
	// Credential returns the decrypted pair for the owning session's read.
	Credential(ctx context.Context, orderID uint) (*provisioningService.CredentialView, error)
	// Rebind rewrites the device binding and reports whether a Provider delivery is
	// needed after the caller's transaction commits (AC-ORDER-016).
	Rebind(ctx context.Context, orderID uint, mac string) (bool, error)
}

type provisioningGateway struct {
	svc provisioningService.ProvisioningService
}

// NewProvisioningGateway adapts the provisioning service to the smaller
// interface above. Fx matches exact types, so this binding is what makes the
// graph buildable.
func NewProvisioningGateway(svc provisioningService.ProvisioningService) ProvisioningGateway {
	return provisioningGateway{svc: svc}
}

func (g provisioningGateway) Prepare(
	ctx context.Context, input *provisioningService.PrepareInput,
) error {
	_, err := g.svc.Prepare(ctx, input)
	return err
}

func (g provisioningGateway) Dispatch(ctx context.Context, orderID uint) error {
	return g.svc.Dispatch(ctx, orderID)
}

func (g provisioningGateway) Release(ctx context.Context, orderID uint) error {
	return g.svc.Release(ctx, orderID)
}

func (g provisioningGateway) Credential(
	ctx context.Context, orderID uint,
) (*provisioningService.CredentialView, error) {
	return g.svc.Credential(ctx, orderID)
}

func (g provisioningGateway) Rebind(
	ctx context.Context, orderID uint, mac string,
) (bool, error) {
	return g.svc.Rebind(ctx, orderID, mac)
}
