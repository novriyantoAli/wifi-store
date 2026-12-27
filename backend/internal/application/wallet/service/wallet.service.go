package service

import (
	"context"
	"time"

	"vibe-ddd-golang/internal/application/wallet/dto"
	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/application/wallet/repository"
	"vibe-ddd-golang/internal/config"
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

// CreditInput is the acknowledgement seam: one Order the Provider accepted earns
// its base price, and the margin between base and final never becomes Provider
// money (AC-SETTLE-001). The amount is the Order's, read by the caller from the
// row it moved, so it cannot be re-derived from a live Product.
type CreditInput struct {
	ProviderID uint
	OrderID    uint
	BasePrice  int64
	Memo       string
}

// CreditResult reports the earning and the balance after it.
type CreditResult struct {
	ProviderID     uint
	CreditedAmount int64
	Balance        int64
	Entry          dto.WalletEntry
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
	// Credit is the acknowledgement seam: it appends the Provider's earning for an
	// accepted Order at its base price, held until `marketplace.provider_hold`
	// passes (ADR 0004, AC-SETTLE-001). It joins the caller's transaction, so the
	// Order's move to active and its earning commit together.
	Credit(ctx context.Context, req *CreditInput) (*CreditResult, error)
}

type walletService struct {
	repo   repository.LedgerRepository
	tx     database.Transactor
	cfg    *config.Config
	logger *zap.Logger
}

func NewWalletService(
	repo repository.LedgerRepository, tx database.Transactor, cfg *config.Config,
	logger *zap.Logger,
) WalletService {
	return &walletService{repo: repo, tx: tx, cfg: cfg, logger: logger}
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
		func(context.Context) (*entity.LedgerEntry, error) {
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
		func(ctx context.Context) (*entity.LedgerEntry, error) {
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
				return nil, response.NewInternalServerException("checkout entry is not a debit")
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

// Credit appends the Provider's earning for one accepted Order. The kind and the
// provider owner are fixed here, not caller-supplied, so a checkout seam cannot
// credit the wrong side of the ledger; the hold is read from configuration, so a
// changed policy needs no code change (ADR 0004).
func (s *walletService) Credit(
	ctx context.Context, req *CreditInput,
) (*CreditResult, error) {
	if req == nil {
		return nil, response.NewBadRequestException("credit request is required")
	}
	if err := validateMovementSource("credit", req.ProviderID, req.OrderID); err != nil {
		return nil, err
	}
	if req.BasePrice <= 0 {
		return nil, response.NewBadRequestException("credit amount must be positive")
	}

	owner := account(entity.OwnerTypeProvider, req.ProviderID)
	availableAt := s.holdUntil()
	entry, balance, err := s.move(ctx, owner, "credit",
		func(context.Context) (*entity.LedgerEntry, error) {
			return &entity.LedgerEntry{
				OwnerType:     owner.Type,
				OwnerID:       owner.ID,
				Kind:          entity.KindEarning,
				Amount:        req.BasePrice,
				Currency:      entity.CurrencyIDR,
				ReferenceType: entity.ReferenceTypeOrder,
				ReferenceID:   req.OrderID,
				AvailableAt:   availableAt,
				Memo:          req.Memo,
			}, nil
		})
	if err != nil {
		return nil, err
	}

	return &CreditResult{
		ProviderID:     req.ProviderID,
		CreditedAmount: req.BasePrice,
		Balance:        balance,
		Entry:          entryResponse(entry),
	}, nil
}

// holdUntil is the instant a freshly credited earning becomes available. A
// non-positive hold means the policy is off and the earning is available at once.
func (s *walletService) holdUntil() *time.Time {
	if s.cfg == nil || s.cfg.Marketplace.ProviderHold <= 0 {
		return nil
	}
	at := time.Now().UTC().Add(s.cfg.Marketplace.ProviderHold)
	return &at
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
// caller's transaction. The entry's amount decides the shortfall test (a negative entry
// may not overdraw), so a refund cannot fire it,
// and prepare runs under the lock so a refund reads the movement it reverses in the
// same statement sequence that writes its counterpart.
func (s *walletService) move(
	ctx context.Context, owner entity.LedgerOwner, noun string,
	prepare func(ctx context.Context) (*entity.LedgerEntry, error),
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
		entry, err = prepare(ctx)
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
		return nil, 0, response.NewInternalServerException("failed to " + noun + " ledger").WithCause(err)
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
