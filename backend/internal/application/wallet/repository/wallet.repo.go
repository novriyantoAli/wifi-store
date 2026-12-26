package repository

import (
	"context"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
	"gorm.io/gorm/clause"
)

// LedgerRepository owns the single append-only ledger table. It performs data
// access only: the shortfall and sign rules live in the service, which owns the
// transaction around LockOwner, Balance, and Create.
type LedgerRepository interface {
	Create(ctx context.Context, entry *entity.LedgerEntry) error
	Balance(ctx context.Context, owner entity.LedgerOwner) (int64, error)
	ListEntries(ctx context.Context, owner entity.LedgerOwner) ([]entity.LedgerEntry, error)
	// EntryByReference returns the owner's entry of one kind that points at a source
	// aggregate. Refund reads the checkout entry through it, so the amount it
	// reverses is the ledger's fact rather than the caller's claim.
	EntryByReference(
		ctx context.Context, owner entity.LedgerOwner, referenceType entity.ReferenceType,
		kind entity.LedgerKind, referenceID uint,
	) (*entity.LedgerEntry, error)
	// LockOwner locks every entry the owner already has. A caller that will
	// change the owner's balance calls it inside its transaction before reading
	// the balance and appending, so two writers serialize on the same rows.
	LockOwner(ctx context.Context, owner entity.LedgerOwner) error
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
	ctx context.Context, owner entity.LedgerOwner,
) (int64, error) {
	var balance int64
	row := r.db.WithContext(ctx).
		Model(&entity.LedgerEntry{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("owner_type = ? AND owner_id = ?", owner.Type, owner.ID).
		Row()
	if err := row.Scan(&balance); err != nil {
		return 0, err
	}
	return balance, nil
}

func (r *ledgerRepository) ListEntries(
	ctx context.Context, owner entity.LedgerOwner,
) ([]entity.LedgerEntry, error) {
	var entries []entity.LedgerEntry
	err := r.db.WithContext(ctx).
		Where("owner_type = ? AND owner_id = ?", owner.Type, owner.ID).
		Order("id ASC").
		Find(&entries).Error
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func (r *ledgerRepository) EntryByReference(
	ctx context.Context, owner entity.LedgerOwner, referenceType entity.ReferenceType,
	kind entity.LedgerKind, referenceID uint,
) (*entity.LedgerEntry, error) {
	var entry entity.LedgerEntry
	err := r.db.WithContext(ctx).
		Where("owner_type = ? AND owner_id = ? AND reference_type = ? AND kind = ? AND reference_id = ?",
			owner.Type, owner.ID, referenceType, kind, referenceID).
		First(&entry).Error
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

func (r *ledgerRepository) LockOwner(ctx context.Context, owner entity.LedgerOwner) error {
	query := r.db.WithContext(ctx).
		Model(&entity.LedgerEntry{}).
		Where("owner_type = ? AND owner_id = ?", owner.Type, owner.ID)
	// SQLite has no row locks, so the clause is skipped there; PostgreSQL
	// obtains the lock the concurrent-checkout proof depends on.
	if r.db.Dialector.Name() != "sqlite" {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var locked []entity.LedgerEntry
	return query.Find(&locked).Error
}
