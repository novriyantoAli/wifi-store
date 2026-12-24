package service

import (
	"context"
	"errors"
	"strings"

	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// WalletService owns the append-only ledger. It never stores a balance; every
// read derives one from the entries, and every debit is a single locked append.
type WalletService interface {
	// Get is API-WALLET-001. Only the owning Account can address a Wallet.
	Get(ctx context.Context, requesterID, accountID uint) (*dto.WalletResponse, error)
	// Debit is the checkout seam T-007 calls inside its own transaction. It
	// locks the Wallet, rejects a shortfall without writing, and appends the
	// negative checkout entry (AC-WALLET-002).
	Debit(ctx context.Context, req *dto.DebitRequest) (*dto.DebitResponse, error)
}

type walletService struct {
	repo   repository.LedgerRepository
	tx     database.Transactor
	logger *zap.Logger
}

func NewWalletService(
	repo repository.LedgerRepository, tx database.Transactor, logger *zap.Logger,
) WalletService {
	return &walletService{repo: repo, tx: tx, logger: logger}
}

func (s *walletService) Get(
	ctx context.Context, requesterID, accountID uint,
) (*dto.WalletResponse, error) {
	if accountID == 0 || requesterID != accountID {
		return nil, response.NewNotFoundException("wallet not found")
	}

	balance, err := s.repo.Balance(ctx, entity.OwnerTypeAccount, accountID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read wallet balance").WithCause(err)
	}
	entries, err := s.repo.ListEntries(ctx, entity.OwnerTypeAccount, accountID)
	if err != nil {
		return nil, response.NewInternalServerException("failed to read wallet entries").WithCause(err)
	}

	res := &dto.WalletResponse{
		AccountID: accountID,
		Balance:   balance,
		Currency:  entity.CurrencyIDR,
		Entries:   make([]dto.WalletEntry, 0, len(entries)),
	}
	for i := range entries {
		res.Entries = append(res.Entries, entryResponse(&entries[i]))
	}
	return res, nil
}

func (s *walletService) Debit(
	ctx context.Context, req *dto.DebitRequest,
) (*dto.DebitResponse, error) {
	if req == nil {
		return nil, response.NewBadRequestException("debit request is required")
	}
	if req.AccountID == 0 {
		return nil, response.NewBadRequestException("account id is required")
	}
	if req.Amount <= 0 {
		return nil, response.NewBadRequestException("debit amount must be positive")
	}
	referenceType := strings.TrimSpace(req.ReferenceType)
	if referenceType == "" || req.ReferenceID == 0 {
		return nil, response.NewBadRequestException("debit reference is required")
	}

	entry := &entity.LedgerEntry{
		OwnerType:     entity.OwnerTypeAccount,
		OwnerID:       req.AccountID,
		Kind:          entity.KindCheckout,
		Amount:        -req.Amount,
		Currency:      entity.CurrencyIDR,
		ReferenceType: referenceType,
		ReferenceID:   req.ReferenceID,
	}

	var balance int64
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		var err error
		balance, err = s.repo.Debit(ctx, entry)
		return err
	})
	if err != nil {
		if errors.Is(err, repository.ErrInsufficientBalance) {
			return nil, response.NewInsufficientBalanceException("wallet balance is insufficient")
		}
		if errors.Is(err, repository.ErrNotDebit) {
			return nil, response.NewBadRequestException("debit amount must be negative")
		}
		return nil, response.NewInternalServerException("failed to debit wallet").WithCause(err)
	}

	return &dto.DebitResponse{
		AccountID: req.AccountID,
		Amount:    req.Amount,
		Balance:   balance,
		Entry:     entryResponse(entry),
	}, nil
}

func entryResponse(entry *entity.LedgerEntry) dto.WalletEntry {
	return dto.WalletEntry{
		ID:            entry.ID,
		Kind:          entry.Kind.String(),
		Amount:        entry.Amount,
		ReferenceType: entry.ReferenceType,
		ReferenceID:   entry.ReferenceID,
		CreatedAt:     entry.CreatedAt,
	}
}
