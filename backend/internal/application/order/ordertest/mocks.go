// Package ordertest holds the order service double handler and composition tests
// share. It lives under internal/application rather than internal/pkg because the
// dependency points one way: application may import pkg, never the reverse, so a
// mock of a domain service cannot live in the shared harness (CLAUDE.md, Layering).
package ordertest

import (
	"context"

	orderDto "vibe-ddd-golang/internal/application/order/dto"
	orderService "vibe-ddd-golang/internal/application/order/service"

	"github.com/stretchr/testify/mock"
)

// MockOrderService is the order service double. One implementation so a test that
// asserts on the service's arguments reads the same mock the handler tests do.
type MockOrderService struct {
	mock.Mock
}

var _ orderService.OrderService = (*MockOrderService)(nil)

func (m *MockOrderService) Checkout(
	ctx context.Context, accountID uint, idempotencyKey string, req *orderDto.CheckoutRequest,
) (*orderService.CheckoutResult, error) {
	args := m.Called(ctx, accountID, idempotencyKey, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderService.CheckoutResult), args.Error(1)
}

func (m *MockOrderService) Cancel(
	ctx context.Context, accountID, orderID uint, req *orderDto.CancelRequest,
) (*orderDto.CancelResponse, error) {
	args := m.Called(ctx, accountID, orderID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderDto.CancelResponse), args.Error(1)
}
