package service

import (
	"context"

	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/response"

	"go.uber.org/zap"
)

// DebitInput is the checkout seam T-007 calls inside its own transaction.
// Amount is the positive amount to remove; the ledger stores it negated. The
// movement is always an Order checkout, so the kind and reference type are not
// caller-supplied and cannot be mislabelled.
type DebitInput struct {
	AccountID   uint
	Amount      int64
	ReferenceID uint
}

// DebitResult reports the movement and the balance after it, so a caller can
// show the post-checkout Wallet without a second read. DebitedAmount is
// positive; Entry.Amount carries the ledger's negative sign.
type DebitResult struct {
	AccountID     uint
	DebitedAmount int64
	Balance       int64
	Entry         dto.WalletEntry
}

// RefundInput is the cancellation seam: it returns one Order's final price to
// its Account's Wallet. Amount is positive and the ledger stores it as a positive
// KindRefund entry, so the ledger's unique (owner, reference, kind) key makes a
// second refund impossible.
type RefundInput struct {
	AccountID   uint
	Amount      int64
	ReferenceID uint
	Memo        string
}

// RefundResult reports the reversal and the balance after it.
type RefundResult struct {
	AccountID      uint
	RefundedAmount int64
	Balance        int64
	Entry          dto.WalletEntry
}

// WalletService owns the append-only ledger. It never stores a balance; every
// read derives one from the entries, and every debit is a locked append.
type WalletService interface {
	// Get is API-WALLET-001. Only the owning Account can address a Wallet.
	Get(ctx context.Context, requesterID, accountID uint) (*dto.WalletResponse, error)
	// Debit is the checkout seam T-007 calls inside its own transaction. It
	// locks the Wallet, rejects a shortfall without writing, and appends the
	// negative checkout entry (AC-WALLET-002).
	Debit(ctx context.Context, req *DebitInput) (*DebitResult, error)
	// Refund is the cancellation seam T-007 calls inside its own transaction. It
	// appends one positive refund for the Order and writes no Provider Balance
	// entry (AC-ORDER-013).
	Refund(ctx context.Context, req *RefundInput) (*RefundResult, error)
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

	entries, err := s.repo.ListEntries(ctx, account(entity.OwnerTypeAccount, accountID))
	if err != nil {
		return nil, response.NewInternalServerException("failed to read wallet entries").WithCause(err)
	}

	res := &dto.WalletResponse{
		AccountID: accountID,
		Currency:  entity.CurrencyIDR.String(),
		Entries:   make([]dto.WalletEntry, 0, len(entries)),
	}
	for i := range entries {
		res.Balance += entries[i].Amount
		res.Entries = append(res.Entries, entryResponse(&entries[i]))
	}
	return res, nil
}

func (s *walletService) Debit(
	ctx context.Context, req *DebitInput,
) (*DebitResult, error) {
	if req == nil {
		return nil, response.NewBadRequestException("debit request is required")
	}
	if err := validateMovement("debit", req.AccountID, req.Amount, req.ReferenceID); err != nil {
		return nil, err
	}

	owner := account(entity.OwnerTypeAccount, req.AccountID)
	entry := &entity.LedgerEntry{
		OwnerType:     owner.Type,
		OwnerID:       owner.ID,
		Kind:          entity.KindCheckout,
		Amount:        -req.Amount,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeOrder,
		ReferenceID:   req.ReferenceID,
	}

	balance, err := s.append(ctx, owner, entry, "debit")
	if err != nil {
		return nil, err
	}

	return &DebitResult{
		AccountID:     req.AccountID,
		DebitedAmount: req.Amount,
		Balance:       balance,
		Entry:         entryResponse(entry),
	}, nil
}

func (s *walletService) Refund(
	ctx context.Context, req *RefundInput,
) (*RefundResult, error) {
	if req == nil {
		return nil, response.NewBadRequestException("refund request is required")
	}
	if err := validateMovement("refund", req.AccountID, req.Amount, req.ReferenceID); err != nil {
		return nil, err
	}

	owner := account(entity.OwnerTypeAccount, req.AccountID)
	entry := &entity.LedgerEntry{
		OwnerType:     owner.Type,
		OwnerID:       owner.ID,
		Kind:          entity.KindRefund,
		Amount:        req.Amount,
		Currency:      entity.CurrencyIDR,
		ReferenceType: entity.ReferenceTypeOrder,
		ReferenceID:   req.ReferenceID,
		Memo:          req.Memo,
	}

	balance, err := s.append(ctx, owner, entry, "refund")
	if err != nil {
		return nil, err
	}

	return &RefundResult{
		AccountID:      req.AccountID,
		RefundedAmount: req.Amount,
		Balance:        balance,
		Entry:          entryResponse(entry),
	}, nil
}

// validateMovement is the shape every wallet movement refuses: no owner, a
// non-positive amount, or no source. The noun keeps the message naming the
// operation the caller invoked rather than the shared path behind it.
func validateMovement(noun string, accountID uint, amount int64, referenceID uint) error {
	if accountID == 0 {
		return response.NewBadRequestException("account id is required")
	}
	if amount <= 0 {
		return response.NewBadRequestException(noun + " amount must be positive")
	}
	if referenceID == 0 {
		return response.NewBadRequestException(noun + " reference is required")
	}
	return nil
}

// append is the one money-movement path a debit and a refund share: lock the
// owner's ledger rows, read the balance, refuse a movement that would overdraw the
// Wallet, insert the entry, and report the balance - all inside the caller's
// transaction. Sign is the entry's, so the shortfall test cannot fire for a refund.
func (s *walletService) append(
	ctx context.Context, owner entity.LedgerOwner, entry *entity.LedgerEntry, noun string,
) (int64, error) {
	var balance int64
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		if err := s.repo.LockOwner(ctx, owner); err != nil {
			return err
		}
		current, err := s.repo.Balance(ctx, owner)
		if err != nil {
			return err
		}
		if entry.Amount < 0 && current < -entry.Amount {
			return response.NewInsufficientBalanceException("wallet balance is insufficient")
		}
		if err := s.repo.Create(ctx, entry); err != nil {
			return err
		}
		balance = current + entry.Amount
		return nil
	})
	if err != nil {
		if appErr, ok := response.As(err); ok {
			return 0, appErr
		}
		return 0, response.NewInternalServerException("failed to " + noun + " wallet").WithCause(err)
	}
	return balance, nil
}

func account(ownerType entity.OwnerType, id uint) entity.LedgerOwner {
	return entity.LedgerOwner{Type: ownerType, ID: id}
}

func entryResponse(entry *entity.LedgerEntry) dto.WalletEntry {
	return dto.WalletEntry{
		ID:            entry.ID,
		Kind:          entry.Kind.String(),
		Amount:        entry.Amount,
		ReferenceType: entry.ReferenceType.String(),
		ReferenceID:   entry.ReferenceID,
		CreatedAt:     entry.CreatedAt,
	}
}
