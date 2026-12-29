package repository

import (
	"context"
	"errors"
	"time"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
)

// ErrTopUpDuplicate reports that a unique Top-Up key or reference is already
// taken. The service decides whether that is an idempotent replay, a lost key
// race, or the refusal API-WALLET-005 answers as 409 CONFLICT.
var ErrTopUpDuplicate = errors.New("top-up unique key taken")

// TopUpRepository owns gateway and manual Top-Up rows. It performs data access
// only: the bounds, lifetime, amount-match, and duplicate-credit rules live in
// the service, which owns the transaction joining the paid move and the credit.
type TopUpRepository interface {
	Create(ctx context.Context, topup *entity.TopUp) error
	FindByID(ctx context.Context, id uint) (*entity.TopUp, error)
	FindByReference(ctx context.Context, reference string) (*entity.TopUp, error)
	FindByAccountAndReference(ctx context.Context, accountID uint, reference string) (*entity.TopUp, error)
	FindByAccountAndKey(ctx context.Context, accountID uint, key string) (*entity.TopUp, error)
	// MarkPaid moves a pending Top-Up to paid in one statement, recording the
	// gateway reference, paid instant, and sanitized raw callback body. It reports
	// whether this call performed the move, so a lost callback race credits once.
	MarkPaid(
		ctx context.Context, id uint, gatewayReference, rawPayload string, paidAt time.Time,
	) (bool, error)
	// AttachGateway records the gateway reference and QR payload after the gateway
	// accepts the transaction, while the row is still pending.
	AttachGateway(ctx context.Context, id uint, gatewayReference, qrString string) error
	// Delete removes a placeholder Top-Up whose gateway create failed, so the same
	// idempotency key can be retried.
	Delete(ctx context.Context, id uint) error
	// StoreRawPayload keeps a rejected callback body for dispute resolution.
	StoreRawPayload(ctx context.Context, id uint, rawPayload string) error
}

type topUpRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewTopUpRepository(p params.Params, logger *zap.Logger) TopUpRepository {
	return &topUpRepository{db: p.MainDB, logger: logger}
}

func (r *topUpRepository) Create(ctx context.Context, topup *entity.TopUp) error {
	r.logger.Info("Creating top-up",
		zap.String("reference", topup.Reference),
		zap.Uint("account_id", topup.AccountID),
		zap.Int64("amount", topup.Amount))
	if err := r.db.WithContext(ctx).Create(topup).Error; err != nil {
		if database.IsDuplicateKey(err) {
			return ErrTopUpDuplicate
		}
		return err
	}
	return nil
}

func (r *topUpRepository) FindByID(
	ctx context.Context, id uint,
) (*entity.TopUp, error) {
	var topup entity.TopUp
	if err := r.db.WithContext(ctx).First(&topup, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &topup, nil
}

func (r *topUpRepository) FindByReference(
	ctx context.Context, reference string,
) (*entity.TopUp, error) {
	var topup entity.TopUp
	if err := r.db.WithContext(ctx).
		Where("reference = ?", reference).
		First(&topup).Error; err != nil {
		return nil, err
	}
	return &topup, nil
}

func (r *topUpRepository) FindByAccountAndReference(
	ctx context.Context, accountID uint, reference string,
) (*entity.TopUp, error) {
	var topup entity.TopUp
	if err := r.db.WithContext(ctx).
		Where("account_id = ? AND reference = ?", accountID, reference).
		First(&topup).Error; err != nil {
		return nil, err
	}
	return &topup, nil
}

func (r *topUpRepository) FindByAccountAndKey(
	ctx context.Context, accountID uint, key string,
) (*entity.TopUp, error) {
	var topup entity.TopUp
	if err := r.db.WithContext(ctx).
		Where("account_id = ? AND idempotency_key = ?", accountID, key).
		First(&topup).Error; err != nil {
		return nil, err
	}
	return &topup, nil
}

func (r *topUpRepository) MarkPaid(
	ctx context.Context, id uint, gatewayReference, rawPayload string, paidAt time.Time,
) (bool, error) {
	result := r.db.WithContext(ctx).
		Model(&entity.TopUp{}).
		Where("id = ? AND status = ?", id, entity.TopUpStatusPending).
		Updates(map[string]any{
			"status":            entity.TopUpStatusPaid,
			"gateway_reference": gatewayReference,
			"raw_payload":       rawPayload,
			"paid_at":           paidAt.UTC(),
		})
	if result.Error != nil {
		if database.IsDuplicateKey(result.Error) {
			return false, ErrTopUpDuplicate
		}
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *topUpRepository) AttachGateway(
	ctx context.Context, id uint, gatewayReference, qrString string,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.TopUp{}).
		Where("id = ? AND status = ?", id, entity.TopUpStatusPending).
		Updates(map[string]any{
			"gateway_reference": gatewayReference,
			"qr_string":         qrString,
		}).Error
}

func (r *topUpRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).
		Where("id = ? AND status = ?", id, entity.TopUpStatusPending).
		Delete(&entity.TopUp{}).Error
}

func (r *topUpRepository) StoreRawPayload(
	ctx context.Context, id uint, rawPayload string,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.TopUp{}).
		Where("id = ?", id).
		Update("raw_payload", rawPayload).Error
}
