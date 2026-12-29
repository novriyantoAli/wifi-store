package repository

import (
	"context"

	"vibe-ddd-golang/internal/application/wallet/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
)

// AdjustmentRepository owns the attributed correction rows the adjustment ledger
// entries point at. It performs data access only; the cap, reason bound, and
// negative-balance policy live in the service.
type AdjustmentRepository interface {
	Create(ctx context.Context, adjustment *entity.Adjustment) error
}

type adjustmentRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewAdjustmentRepository(p params.Params, logger *zap.Logger) AdjustmentRepository {
	return &adjustmentRepository{db: p.MainDB, logger: logger}
}

func (r *adjustmentRepository) Create(ctx context.Context, adjustment *entity.Adjustment) error {
	r.logger.Info("Creating adjustment",
		zap.Uint("account_id", adjustment.AccountID),
		zap.Int64("amount", adjustment.Amount))
	return r.db.WithContext(ctx).Create(adjustment).Error
}
