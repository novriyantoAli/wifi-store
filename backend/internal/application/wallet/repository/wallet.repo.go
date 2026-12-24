package repository

import (
	"context"
	"errors"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
	"gorm.io/gorm/clause"
)

// ErrInsufficientBalance means the owner's derived balance cannot cover a
// debit. The debit writes nothing when it returns this error.
var ErrInsufficientBalance = errors.New("insufficient balance")

// ErrNotDebit means Debit was handed a non-negative amount. Direction belongs to
// the kind, so a debit must be negative.
var ErrNotDebit = errors.New("debit amount must be negative")

// LedgerRepository owns the single append-only ledger table. There is no stored
// balance: Balance is always SUM(amount) over the owner's entries.
type LedgerRepository interface {
	Create(ctx context.Context, entry *entity.LedgerEntry) error
	Balance(ctx context.Context, ownerType entity.OwnerType, ownerID uint) (int64, error)
	ListEntries(ctx context.Context, ownerType entity.OwnerType, ownerID uint) ([]entity.LedgerEntry, error)
	// Debit locks the owner's entries, re-reads the derived balance, and appends
	// one negative entry only when the balance covers it. It must run inside a
	// transaction supplied by the caller (the service opens it) so the lock is
	// held from the balance read through the write.
	Debit(ctx context.Context, entry *entity.LedgerEntry) (int64, error)
}

type ledgerRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewLedgerRepository(p params.Params, logger *zap.Logger) LedgerRepository {
	return &ledgerRepository{db: p.MainDB, logger: logger}
}

func (r *ledgerRepository) Create(ctx context.Context, entry *entity.LedgerEntry) error {
	r.logger.Info("Appending ledger entry",
		zap.String("owner_type", entry.OwnerType.String()),
		zap.Uint("owner_id", entry.OwnerID),
		zap.String("kind", entry.Kind.String()),
		zap.Int64("amount", entry.Amount))
	return r.db.WithContext(ctx).Create(entry).Error
}

func (r *ledgerRepository) Balance(
	ctx context.Context, ownerType entity.OwnerType, ownerID uint,
) (int64, error) {
	var balance int64
	row := r.db.WithContext(ctx).
		Model(&entity.LedgerEntry{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("owner_type = ? AND owner_id = ?", ownerType, ownerID).
		Row()
	if err := row.Scan(&balance); err != nil {
		return 0, err
	}
	return balance, nil
}

func (r *ledgerRepository) ListEntries(
	ctx context.Context, ownerType entity.OwnerType, ownerID uint,
) ([]entity.LedgerEntry, error) {
	var entries []entity.LedgerEntry
	err := r.db.WithContext(ctx).
		Where("owner_type = ? AND owner_id = ?", ownerType, ownerID).
		Order("id ASC").
		Find(&entries).Error
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func (r *ledgerRepository) Debit(
	ctx context.Context, entry *entity.LedgerEntry,
) (int64, error) {
	if entry.Amount >= 0 {
		return 0, ErrNotDebit
	}

	if err := r.lockOwner(ctx, entry.OwnerType, entry.OwnerID); err != nil {
		return 0, err
	}

	balance, err := r.Balance(ctx, entry.OwnerType, entry.OwnerID)
	if err != nil {
		return 0, err
	}
	if balance+entry.Amount < 0 {
		return 0, ErrInsufficientBalance
	}

	if err := r.Create(ctx, entry); err != nil {
		return 0, err
	}
	return balance + entry.Amount, nil
}

// lockOwner takes a write lock over every entry the owner already has. SQLite
// has no row locks, so the clause is skipped there; PostgreSQL obtains the lock
// the concurrent-checkout proof depends on.
func (r *ledgerRepository) lockOwner(
	ctx context.Context, ownerType entity.OwnerType, ownerID uint,
) error {
	query := r.db.WithContext(ctx).
		Model(&entity.LedgerEntry{}).
		Where("owner_type = ? AND owner_id = ?", ownerType, ownerID)
	if r.db.Dialector.Name() != "sqlite" {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var locked []entity.LedgerEntry
	return query.Find(&locked).Error
}
