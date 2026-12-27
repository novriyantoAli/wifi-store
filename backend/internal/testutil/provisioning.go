package testutil

import (
	"context"
	"time"

	"vibe-ddd-golang/internal/application/provisioning/dto"
	provisioningService "vibe-ddd-golang/internal/application/provisioning/service"
)

// NoopProvisioningGateway is the order-side provisioning double: it accepts
// every call and changes nothing, so a composition test can build the order
// graph without a provisioning database.
type NoopProvisioningGateway struct{}

func (NoopProvisioningGateway) Prepare(
	context.Context, *provisioningService.PrepareInput,
) error {
	return nil
}

func (NoopProvisioningGateway) Dispatch(context.Context, uint) error { return nil }

func (NoopProvisioningGateway) Release(context.Context, uint) error { return nil }

func (NoopProvisioningGateway) Credential(
	context.Context, uint,
) (*provisioningService.CredentialView, error) {
	return nil, nil
}

func (NoopProvisioningGateway) Rebind(context.Context, uint, string) (bool, error) {
	return false, nil
}

// MockProvisioningService is the provisioning service double for fx composition
// tests. It implements every method as a no-op; a behaviour test uses the real
// service instead.
type MockProvisioningService struct{}

func (*MockProvisioningService) Prepare(
	context.Context, *provisioningService.PrepareInput,
) (*provisioningService.CredentialView, error) {
	return &provisioningService.CredentialView{}, nil
}

func (*MockProvisioningService) Dispatch(context.Context, uint) error { return nil }

func (*MockProvisioningService) Release(context.Context, uint) error { return nil }

func (*MockProvisioningService) Rebind(context.Context, uint, string) (bool, error) {
	return false, nil
}

func (*MockProvisioningService) Credential(
	context.Context, uint,
) (*provisioningService.CredentialView, error) {
	return nil, nil
}

func (*MockProvisioningService) Acknowledge(
	context.Context, string, *dto.AcknowledgeRequest,
) (*dto.AcknowledgeResponse, error) {
	return &dto.AcknowledgeResponse{}, nil
}

func (*MockProvisioningService) PullScript(
	context.Context, string, string,
) (*dto.PullDocument, error) {
	return &dto.PullDocument{}, nil
}

func (*MockProvisioningService) RetryDue(context.Context, time.Time) error { return nil }
