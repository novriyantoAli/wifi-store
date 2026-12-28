// Package wallettest holds the wallet service double other domains' composition
// tests use. It lives under internal/application because the dependency points one
// way: application may import pkg, never the reverse, so a double of a domain service
// cannot live in the shared harness (CLAUDE.md, Layering).
package wallettest

import (
	"context"

	walletDto "vibe-ddd-golang/internal/application/wallet/dto"
	walletService "vibe-ddd-golang/internal/application/wallet/service"

	"github.com/stretchr/testify/mock"
)

// MockWalletService is the wallet service double.
type MockWalletService struct {
	mock.Mock
}

var _ walletService.WalletService = (*MockWalletService)(nil)

func (m *MockWalletService) Get(
	ctx context.Context, requesterID, accountID uint,
) (*walletDto.WalletResponse, error) {
	args := m.Called(ctx, requesterID, accountID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletDto.WalletResponse), args.Error(1)
}

func (m *MockWalletService) Debit(
	ctx context.Context, req *walletService.DebitInput,
) (*walletService.DebitResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletService.DebitResult), args.Error(1)
}

func (m *MockWalletService) Refund(
	ctx context.Context, req *walletService.RefundInput,
) (*walletService.RefundResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletService.RefundResult), args.Error(1)
}

func (m *MockWalletService) Credit(
	ctx context.Context, req *walletService.CreditInput,
) (*walletService.CreditResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletService.CreditResult), args.Error(1)
}

func (m *MockWalletService) Reverse(
	ctx context.Context, req *walletService.ReverseInput,
) (*walletService.ReverseResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*walletService.ReverseResult), args.Error(1)
}
