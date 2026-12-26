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

// RefundInput is the cancellation seam: it returns one Order's money to its
// Account's Wallet. It names the source, not the amount - the Wallet reads the
// Order's checkout entry and reverses exactly what was debited - so a caller cannot
// refund a number the ledger never moved.
type RefundInput struct {
	AccountID   uint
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
	// reverses the Order's checkout entry, so the amount is the ledger's, and writes
	// no Provider Balance entry (AC-ORDER-013).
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
	if err := validateMovementSource("debit", req.AccountID, req.ReferenceID); err != nil {
		return nil, err
	}
	if req.Amount <= 0 {
		return nil, response.NewBadRequestException("debit amount must be positive")
	}

	owner := account(entity.OwnerTypeAccount, req.AccountID)
	entry, balance, err := s.move(ctx, owner, "debit",
		func(context.Context, int64) (*entity.LedgerEntry, error) {
			return &entity.LedgerEntry{
				OwnerType:     owner.Type,
				OwnerID:       owner.ID,
				Kind:          entity.KindCheckout,
				Amount:        -req.Amount,
				Currency:      entity.CurrencyIDR,
				ReferenceType: entity.ReferenceTypeOrder,
				ReferenceID:   req.ReferenceID,
			}, nil
		})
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
	if err := validateMovementSource("refund", req.AccountID, req.ReferenceID); err != nil {
		return nil, err
	}

	owner := account(entity.OwnerTypeAccount, req.AccountID)
	entry, balance, err := s.move(ctx, owner, "refund",
		func(ctx context.Context, _ int64) (*entity.LedgerEntry, error) {
			debited, err := s.repo.EntryByReference(ctx, owner,
				entity.ReferenceTypeOrder, entity.KindCheckout, req.ReferenceID)
			if err != nil {
				if database.IsNotFound(err) {
					return nil, response.NewInternalServerException(
						"no checkout entry to refund").WithCause(err)
				}
				return nil, err
			}
			if debited.Amount >= 0 {
				return nil, response.NewInternalServerException(
					"checkout entry is not a debit").WithCause(err)
			}
			return &entity.LedgerEntry{
				OwnerType:     owner.Type,
				OwnerID:       owner.ID,
				Kind:          entity.KindRefund,
				Amount:        -debited.Amount,
				Currency:      entity.CurrencyIDR,
				ReferenceType: entity.ReferenceTypeOrder,
				ReferenceID:   req.ReferenceID,
				Memo:          req.Memo,
			}, nil
		})
	if err != nil {
		return nil, err
	}

	return &RefundResult{
		AccountID:      req.AccountID,
		RefundedAmount: entry.Amount,
		Balance:        balance,
		Entry:          entryResponse(entry),
	}, nil
}

// validateMovementSource is the shape every movement refuses: no owner, or no
// source aggregate to point at. The noun keeps the message naming the operation the
// caller invoked rather than the shared path behind it.
func validateMovementSource(noun string, accountID, referenceID uint) error {
	if accountID == 0 {
		return response.NewBadRequestException("account id is required")
	}
	if referenceID == 0 {
		return response.NewBadRequestException(noun + " reference is required")
	}
	return nil
}

// move is the one money-movement path a debit and a refund share: lock the owner's
// ledger rows, read the balance, let prepare build the entry, refuse a debit that
// would overdraw the Wallet, append the entry, and report the balance - all inside the
// caller's transaction. Sign decides the shortfall test, so a refund cannot fire it,
// and prepare runs under the lock so a refund reads the movement it reverses in the
// same statement sequence that writes its counterpart.
func (s *walletService) move(
	ctx context.Context, owner entity.LedgerOwner, noun string,
	prepare func(ctx context.Context, current int64) (*entity.LedgerEntry, error),
) (*entity.LedgerEntry, int64, error) {
	var entry *entity.LedgerEntry
	var balance int64
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		if err := s.repo.LockOwner(ctx, owner); err != nil {
			return err
		}
		current, err := s.repo.Balance(ctx, owner)
		if err != nil {
			return err
		}
		entry, err = prepare(ctx, current)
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
			return nil, 0, appErr
		}
		return nil, 0, response.NewInternalServerException("failed to " + noun + " wallet").WithCause(err)
	}
	return entry, balance, nil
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
