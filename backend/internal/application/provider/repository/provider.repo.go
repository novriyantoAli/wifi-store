package repository

import (
	"context"
	"errors"

	"vibe-ddd-golang/internal/application/provider/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ProviderRepository owns the Provider aggregate and its membership link.
// Membership is read per request so revoking it takes effect immediately
// (ADR 0006).
type ProviderRepository interface {
	Create(ctx context.Context, provider *entity.Provider) error
	// Decide records an Admin approve/reject decision. It writes only the decision
	// columns, and only while the stored status still equals from — the state the
	// service decided against, passed down so the repository holds no transition
	// rule of its own (the catalog repository takes StatusFrom the same way). A
	// decision therefore cannot revert a value another request set between its read
	// and its write, and two decisions racing cannot both land. Margin is
	// Admin-owned but belongs to the catalog margin operation (API-CATALOG-003), so
	// this write leaves it alone.
	Decide(ctx context.Context, provider *entity.Provider, from entity.ProviderStatus) error
	// UpdateSwitches replaces both switch columns together and writes no other
	// field, so one switch can never silently change the other. A write that
	// matched no row reports ErrProviderGone.
	UpdateSwitches(ctx context.Context, id uint, salesSuspended, settlementFrozen bool) error
	// UpdateMargin writes only the default margin, the one Provider column the
	// catalog domain sets after creation (API-CATALOG-003). A write that matched no
	// row reports ErrProviderGone.
	UpdateMargin(ctx context.Context, id uint, margin int64) error

	GetByID(ctx context.Context, id uint) (*entity.Provider, error)
	GetByOwnerUserID(ctx context.Context, userID uint) (*entity.Provider, error)
	GetByKey(ctx context.Context, key string) (*entity.Provider, error)
	// GetByProvisioningTokenHash resolves the pull token's hash to its Provider.
	// The plaintext token is never stored, so this is the only lookup a pull
	// request can perform (ADR 0005).
	GetByProvisioningTokenHash(ctx context.Context, hash string) (*entity.Provider, error)
	GetActiveByName(ctx context.Context, name string) (*entity.Provider, error)

	CreateMember(ctx context.Context, member *entity.ProviderMember) error
	GetMemberByUserID(ctx context.Context, userID uint) (*entity.ProviderMember, error)
}

type providerRepository struct {
	db     *database.Database
	logger *zap.Logger
}

// ErrNotPending reports a decision that lost the race: the Provider is no longer
// pending, so the write was refused instead of overwriting another decision.
var ErrNotPending = errors.New("provider is not pending")

// ErrProviderGone reports a write whose row no longer exists. Every write on this
// aggregate returns it, so the seam can tell "gone" from "written" instead of
// letting a missing row pass as success (the catalog repository does the same).
var ErrProviderGone = errors.New("provider is gone")

// decisionColumns are the Provider columns an Admin approve/reject writes. Naming
// them keeps margin out of the write: the margin is set by its own operation
// (API-CATALOG-003), so a decision cannot revert it from the read it started on.
var decisionColumns = []string{
	"status", "rejection_reason", "decided_by", "decided_at", "adapter_certificate_fingerprint",
}

func NewProviderRepository(p params.Params, logger *zap.Logger) ProviderRepository {
	return &providerRepository{db: p.MainDB, logger: logger}
}

func (r *providerRepository) Create(ctx context.Context, provider *entity.Provider) error {
	r.logger.Info("Creating provider", zap.String("key", provider.Key))
	return r.db.WithContext(ctx).Create(provider).Error
}

func (r *providerRepository) Decide(
	ctx context.Context, provider *entity.Provider, from entity.ProviderStatus,
) error {
	r.logger.Info("Deciding provider",
		zap.Uint("id", provider.ID),
		zap.String("from", from.String()),
		zap.String("to", provider.Status.String()))
	result := r.db.WithContext(ctx).Model(&entity.Provider{}).
		Where("id = ? AND status = ?", provider.ID, from).
		Select(decisionColumns).
		Updates(provider)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	// The write matched nothing: either the row is gone or the status moved on. A
	// count tells the two apart, so a deleted Provider is NOT_FOUND rather than a
	// fabricated 409 (ADR 0008).
	exists, err := database.RowExists(ctx, r.db, &entity.Provider{}, provider.ID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrProviderGone
	}
	return ErrNotPending
}

func (r *providerRepository) UpdateSwitches(
	ctx context.Context, id uint, salesSuspended, settlementFrozen bool,
) error {
	r.logger.Info("Setting provider switches", zap.Uint("id", id))
	result := r.db.WithContext(ctx).Model(&entity.Provider{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"sales_suspended":   salesSuspended,
			"settlement_frozen": settlementFrozen,
		})
	return r.requireRow(ctx, id, result)
}

func (r *providerRepository) UpdateMargin(ctx context.Context, id uint, margin int64) error {
	r.logger.Info("Setting provider margin", zap.Uint("id", id), zap.Int64("margin", margin))
	result := r.db.WithContext(ctx).Model(&entity.Provider{}).
		Where("id = ?", id).
		Update("margin", margin)
	return r.requireRow(ctx, id, result)
}

// requireRow answers a write that matched no row with ErrProviderGone, so every
// write on this aggregate answers the same way. A zero-row result is not proof
// the row is missing — a write of the values already stored reports zero on some
// drivers — so it asks the row before answering.
func (r *providerRepository) requireRow(ctx context.Context, id uint, result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	exists, err := database.RowExists(ctx, r.db, &entity.Provider{}, id)
	if err != nil {
		return err
	}
	if !exists {
		r.logger.Info("Provider write matched no row", zap.Uint("id", id))
		return ErrProviderGone
	}
	return nil
}

func (r *providerRepository) GetByID(ctx context.Context, id uint) (*entity.Provider, error) {
	var provider entity.Provider
	if err := r.db.WithContext(ctx).First(&provider, id).Error; err != nil {
		return nil, err
	}
	return &provider, nil
}

// GetByOwnerUserID returns the Account's most recent application so a rejected
// Provider stays readable after the Account reapplies.
func (r *providerRepository) GetByOwnerUserID(
	ctx context.Context, userID uint,
) (*entity.Provider, error) {
	var provider entity.Provider
	if err := r.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("id DESC").
		First(&provider).Error; err != nil {
		return nil, err
	}
	return &provider, nil
}

func (r *providerRepository) GetActiveByName(
	ctx context.Context, name string,
) (*entity.Provider, error) {
	var provider entity.Provider
	err := r.db.WithContext(ctx).
		Where("name = ? AND status <> ?", name, entity.ProviderStatusRejected).
		First(&provider).Error
	if err != nil {
		return nil, err
	}
	return &provider, nil
}

func (r *providerRepository) GetByProvisioningTokenHash(
	ctx context.Context, hash string,
) (*entity.Provider, error) {
	var provider entity.Provider
	err := r.db.WithContext(ctx).
		Where("provisioning_token_hash = ?", hash).
		First(&provider).Error
	if err != nil {
		return nil, err
	}
	return &provider, nil
}

func (r *providerRepository) GetByKey(ctx context.Context, key string) (*entity.Provider, error) {
	var provider entity.Provider
	if err := r.db.WithContext(ctx).Where("key = ?", key).First(&provider).Error; err != nil {
		return nil, err
	}
	return &provider, nil
}

func (r *providerRepository) CreateMember(
	ctx context.Context, member *entity.ProviderMember,
) error {
	r.logger.Info("Creating provider member",
		zap.Uint("provider_id", member.ProviderID), zap.Uint("user_id", member.UserID))
	return r.db.WithContext(ctx).Create(member).Error
}

func (r *providerRepository) GetMemberByUserID(
	ctx context.Context, userID uint,
) (*entity.ProviderMember, error) {
	var member entity.ProviderMember
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&member).Error; err != nil {
		return nil, err
	}
	return &member, nil
}
