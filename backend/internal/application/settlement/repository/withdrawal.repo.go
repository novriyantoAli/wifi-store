package repository

import (
	"context"
	"errors"
	"time"

	"vibe-ddd-golang/internal/application/settlement/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
)

// ErrWithdrawalKeyTaken reports that another request already claimed the same
// (Provider, idempotency key). The service answers it from the stored row.
var ErrWithdrawalKeyTaken = errors.New("withdrawal idempotency key taken")

// ErrWithdrawalClaimTaken reports that another withdrawal already reserved one of
// the entries this request picked. The reservation stops the transaction instead
// of retrying, because a second pick would be a different policy decision.
var ErrWithdrawalClaimTaken = errors.New("withdrawal claim already taken")

// ErrWithdrawalGone reports that the Withdrawal does not exist.
var ErrWithdrawalGone = errors.New("withdrawal is gone")

// ErrWithdrawalPreconditionChanged reports that the withdrawal is no longer in
// the state the service read. The service, not the repository, decides what that
// means for the request (ADR 0008).
var ErrWithdrawalPreconditionChanged = errors.New("withdrawal status changed")

// WithdrawalRepository owns withdrawals and the claims that reserve ledger
// entries for them. It performs data access only: the hold, threshold, balance,
// and decision rules live in the service, which owns the transaction that joins
// the ledger lock.
type WithdrawalRepository interface {
	// Create inserts the withdrawal and its claims. It joins the caller's
	// transaction, so a withdrawal never commits without its reservation or the
	// other way around.
	Create(ctx context.Context, withdrawal *entity.Withdrawal, entryIDs []uint) error
	FindByProviderAndKey(ctx context.Context, providerID uint, key string) (*entity.Withdrawal, error)
	GetByID(ctx context.Context, id uint) (*entity.Withdrawal, error)
	ListByProvider(ctx context.Context, providerID uint) ([]entity.Withdrawal, error)
	// ClaimedEntryIDs is every ledger entry reserved by one of the Provider's
	// live withdrawals. A rejected withdrawal has no claims left, so the set is
	// exactly what a balance read must subtract from available.
	ClaimedEntryIDs(ctx context.Context, providerID uint) (map[uint]struct{}, error)
	// Decide moves the withdrawal out of `from` in one statement. A zero-row
	// write is answered from the row: gone, or a precondition that no longer
	// holds (ADR 0008).
	Decide(
		ctx context.Context, id uint, from entity.WithdrawalStatus, to entity.WithdrawalStatus,
		decidedBy uint, at time.Time,
	) error
	// ReleaseClaims deletes the reservation a rejection releases, returning the
	// earnings to available (AC-SETTLE-009).
	ReleaseClaims(ctx context.Context, withdrawalID uint) error
}

type withdrawalRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewWithdrawalRepository(p params.Params, logger *zap.Logger) WithdrawalRepository {
	return &withdrawalRepository{db: p.MainDB, logger: logger}
}

func (r *withdrawalRepository) Create(
	ctx context.Context, withdrawal *entity.Withdrawal, entryIDs []uint,
) error {
	r.logger.Info("Creating withdrawal",
		zap.Uint("provider_id", withdrawal.ProviderID),
		zap.Int64("amount", withdrawal.Amount),
		zap.Int("claims", len(entryIDs)))
	if err := r.db.WithContext(ctx).Create(withdrawal).Error; err != nil {
		if database.IsDuplicateKey(err) {
			return ErrWithdrawalKeyTaken
		}
		return err
	}
	claims := make([]entity.WithdrawalClaim, 0, len(entryIDs))
	for _, entryID := range entryIDs {
		claims = append(claims, entity.WithdrawalClaim{
			WithdrawalID:  withdrawal.ID,
			LedgerEntryID: entryID,
		})
	}
	if len(claims) == 0 {
		return nil
	}
	if err := r.db.WithContext(ctx).Create(&claims).Error; err != nil {
		if database.IsDuplicateKey(err) {
			// The claim index is the AC-SETTLE-010 backstop: the earning was
			// reserved by another withdrawal between this request's read and its
			// write, and this request reserves nothing.
			return ErrWithdrawalClaimTaken
		}
		return err
	}
	return nil
}

func (r *withdrawalRepository) FindByProviderAndKey(
	ctx context.Context, providerID uint, key string,
) (*entity.Withdrawal, error) {
	var withdrawal entity.Withdrawal
	err := r.db.WithContext(ctx).
		Where("provider_id = ? AND idempotency_key = ?", providerID, key).
		First(&withdrawal).Error
	if err != nil {
		return nil, err
	}
	return &withdrawal, nil
}

func (r *withdrawalRepository) GetByID(
	ctx context.Context, id uint,
) (*entity.Withdrawal, error) {
	var withdrawal entity.Withdrawal
	if err := r.db.WithContext(ctx).First(&withdrawal, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &withdrawal, nil
}

func (r *withdrawalRepository) ListByProvider(
	ctx context.Context, providerID uint,
) ([]entity.Withdrawal, error) {
	var withdrawals []entity.Withdrawal
	err := r.db.WithContext(ctx).
		Where("provider_id = ?", providerID).
		Order("id DESC").
		Find(&withdrawals).Error
	if err != nil {
		return nil, err
	}
	return withdrawals, nil
}

func (r *withdrawalRepository) ClaimedEntryIDs(
	ctx context.Context, providerID uint,
) (map[uint]struct{}, error) {
	var entryIDs []uint
	err := r.db.WithContext(ctx).
		Model(&entity.WithdrawalClaim{}).
		Joins("JOIN withdrawals ON withdrawals.id = withdrawal_claims.withdrawal_id").
		Where("withdrawals.provider_id = ?", providerID).
		Pluck("withdrawal_claims.ledger_entry_id", &entryIDs).Error
	if err != nil {
		return nil, err
	}
	claimed := make(map[uint]struct{}, len(entryIDs))
	for _, id := range entryIDs {
		claimed[id] = struct{}{}
	}
	return claimed, nil
}

func (r *withdrawalRepository) Decide(
	ctx context.Context, id uint, from entity.WithdrawalStatus, to entity.WithdrawalStatus,
	decidedBy uint, at time.Time,
) error {
	r.logger.Info("Deciding withdrawal",
		zap.Uint("withdrawal_id", id),
		zap.String("from", from.String()),
		zap.String("to", to.String()))
	result := r.db.WithContext(ctx).
		Model(&entity.Withdrawal{}).
		Where("id = ? AND status = ?", id, from).
		Updates(map[string]any{
			"status":     to,
			"decided_by": decidedBy,
			"decided_at": at,
			"updated_at": at,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	// The count alone cannot say whether the row is gone or moved on, so the miss
	// is answered from the row (ADR 0008).
	var stored entity.Withdrawal
	err := r.db.WithContext(ctx).Select("status").First(&stored, "id = ?", id).Error
	if database.IsNotFound(err) {
		return ErrWithdrawalGone
	}
	if err != nil {
		return err
	}
	return ErrWithdrawalPreconditionChanged
}

func (r *withdrawalRepository) ReleaseClaims(ctx context.Context, withdrawalID uint) error {
	return r.db.WithContext(ctx).
		Where("withdrawal_id = ?", withdrawalID).
		Delete(&entity.WithdrawalClaim{}).Error
}
