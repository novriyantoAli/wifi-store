// Package ordertest holds the order service double handler and composition tests
// share. It lives under internal/application rather than internal/pkg because the
// dependency points one way: application may import pkg, never the reverse, so a
// mock of a domain service cannot live in the shared harness (CLAUDE.md, Layering).
package ordertest

import (
	"context"

	orderDto "vibe-ddd-golang/internal/application/order/dto"
	orderService "vibe-ddd-golang/internal/application/order/service"
	userEntity "vibe-ddd-golang/internal/application/user/entity"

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

func (m *MockOrderService) Get(
	ctx context.Context, actorID uint, role userEntity.UserRole, orderID uint,
) (*orderDto.OrderResponse, error) {
	args := m.Called(ctx, actorID, role, orderID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderDto.OrderResponse), args.Error(1)
}

func (m *MockOrderService) List(
	ctx context.Context, accountID uint, query *orderDto.OrderListQuery,
) (*orderDto.OrderListResponse, error) {
	args := m.Called(ctx, accountID, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderDto.OrderListResponse), args.Error(1)
}

func (m *MockOrderService) CsSearch(
	ctx context.Context, query *orderDto.CsOrderSearchQuery,
) (*orderDto.OrderListResponse, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderDto.OrderListResponse), args.Error(1)
}

func (m *MockOrderService) Refund(
	ctx context.Context, actorID uint, role userEntity.UserRole, orderID uint,
	req *orderDto.RefundRequest,
) (*orderDto.RefundResponse, error) {
	args := m.Called(ctx, actorID, role, orderID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*orderDto.RefundResponse), args.Error(1)
}
