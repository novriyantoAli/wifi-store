package repository

import (
	"context"
	"time"

	"vibe-ddd-golang/internal/application/provisioning/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CredentialRepository owns the credentials row. It performs data access only:
// the retry schedule, the window, and the acknowledgement rules live in the
// service, which hands every write its preconditions. Each conditional write
// returns whether it landed so the service can classify a miss, the same shape
// the Order aggregate uses (ADR 0008).
type CredentialRepository interface {
	// Create inserts the one credential an Order owns. A duplicate Order id means
	// another checkout already prepared it; the service reads and reuses that row.
	Create(ctx context.Context, credential *entity.Credential) error
	GetByOrderID(ctx context.Context, orderID uint) (*entity.Credential, error)
	// GetByOrderAndUsername is the acknowledgement lookup: it scopes the username
	// to its Order, so a username from another Order is NOT_FOUND rather than a
	// cross-Order write.
	GetByOrderAndUsername(ctx context.Context, orderID uint, username string) (*entity.Credential, error)
	// ListOpenByProvider returns the credentials a pull document may still carry,
	// ordered by Order id so the same state always produces the same document.
	ListOpenByProvider(ctx context.Context, providerID uint) ([]entity.Credential, error)
	// MarkAcknowledged claims the acknowledgement while it is still unclaimed. It
	// reports false when another caller won, which the service answers as
	// already_acknowledged.
	MarkAcknowledged(ctx context.Context, id uint, at time.Time) (bool, error)
	// MarkClosed retires a credential whose Order will never dispatch it.
	MarkClosed(ctx context.Context, id uint, at time.Time) (bool, error)
	// MarkExhausted records that the retry window ran out, leaving the credential
	// open for a late acknowledgement.
	MarkExhausted(ctx context.Context, id uint, at time.Time) (bool, error)
	// RecordAttempt increments attempts, stores the adapter failure, and schedules
	// (or clears) the next attempt.
	RecordAttempt(ctx context.Context, id uint, failure string, next *time.Time, at time.Time) error
	// ClearScheduledRetry removes a due attempt after the Provider answered, even
	// when the answer was not the first one (a re-bind delivery).
	ClearScheduledRetry(ctx context.Context, id uint, at time.Time) error
	// ScheduleRetry sets a due attempt without counting one. A re-bind asks for a
	// redelivery of the same credential; it is not a dispatch attempt until the
	// adapter is actually called.
	ScheduleRetry(ctx context.Context, id uint, next time.Time, at time.Time) error
	// ReopenForRebind clears a Provider answer so a pull document serves the
	// credential again with its new binding. Without it the document's
	// "not yet acknowledged" rule would keep the old MAC on the router forever
	// (AC-ORDER-016).
	ReopenForRebind(ctx context.Context, id uint, at time.Time) error
	// ListDue returns credentials a retry is due for: open, not exhausted, and
	// with next_attempt_at at or before now.
	ListDue(ctx context.Context, now time.Time) ([]entity.Credential, error)
	// ListWindowExpired returns open, not-yet-exhausted credentials created at or
	// before cutoff: the retry window is spent.
	ListWindowExpired(ctx context.Context, cutoff time.Time) ([]entity.Credential, error)
	// UpdateBoundMAC rewrites the device binding in place. The username and
	// password are deliberately absent: a re-bind changes where the credential
	// works, never what it is (AC-ORDER-016).
	UpdateBoundMAC(ctx context.Context, id uint, mac string, at time.Time) error
}

type credentialRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewCredentialRepository(p params.Params, logger *zap.Logger) CredentialRepository {
	return &credentialRepository{db: p.MainDB, logger: logger}
}

func (r *credentialRepository) Create(ctx context.Context, credential *entity.Credential) error {
	// The password ciphertext, the MAC, and the profile are deliberately absent:
	// AC-ORDER-020 forbids a credential or adapter secret in a log line.
	r.logger.Info("Preparing credential",
		zap.Uint("order_id", credential.OrderID),
		zap.Uint("provider_id", credential.ProviderID))
	return r.db.WithContext(ctx).Create(credential).Error
}

func (r *credentialRepository) GetByOrderID(
	ctx context.Context, orderID uint,
) (*entity.Credential, error) {
	var credential entity.Credential
	if err := r.db.WithContext(ctx).
		Where("order_id = ?", orderID).
		First(&credential).Error; err != nil {
		return nil, err
	}
	return &credential, nil
}

func (r *credentialRepository) GetByOrderAndUsername(
	ctx context.Context, orderID uint, username string,
) (*entity.Credential, error) {
	var credential entity.Credential
	if err := r.db.WithContext(ctx).
		Where("order_id = ? AND username = ?", orderID, username).
		First(&credential).Error; err != nil {
		return nil, err
	}
	return &credential, nil
}

func (r *credentialRepository) ListOpenByProvider(
	ctx context.Context, providerID uint,
) ([]entity.Credential, error) {
	var credentials []entity.Credential
	err := r.db.WithContext(ctx).
		Where("provider_id = ? AND acknowledged_at IS NULL AND closed_at IS NULL", providerID).
		Order("order_id ASC").
		Find(&credentials).Error
	if err != nil {
		return nil, err
	}
	return credentials, nil
}

func (r *credentialRepository) MarkAcknowledged(
	ctx context.Context, id uint, at time.Time,
) (bool, error) {
	result := r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ? AND acknowledged_at IS NULL", id).
		Updates(map[string]any{
			"acknowledged_at": at,
			// The Provider answered, so any scheduled retry is spent
			// (API-PROV-007: applied clears retries).
			"next_attempt_at": nil,
			"updated_at":      at,
		})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *credentialRepository) MarkClosed(ctx context.Context, id uint, at time.Time) (bool, error) {
	return r.claim(ctx, id, "closed_at", at)
}

func (r *credentialRepository) MarkExhausted(
	ctx context.Context, id uint, at time.Time,
) (bool, error) {
	return r.claim(ctx, id, "exhausted_at", at)
}

// claim is the one conditional terminal write: the column is set only while it is
// still null, so the caller that loses the race is told it did (API-PROV-007's
// already_acknowledged answer).
func (r *credentialRepository) claim(
	ctx context.Context, id uint, column string, at time.Time,
) (bool, error) {
	result := r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ? AND "+column+" IS NULL", id).
		Updates(map[string]any{
			column:       at,
			"updated_at": at,
		})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *credentialRepository) ClearScheduledRetry(
	ctx context.Context, id uint, at time.Time,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"next_attempt_at": nil,
			"updated_at":      at,
		}).Error
}

func (r *credentialRepository) ScheduleRetry(
	ctx context.Context, id uint, next time.Time, at time.Time,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"next_attempt_at": next,
			"updated_at":      at,
		}).Error
}

func (r *credentialRepository) ReopenForRebind(
	ctx context.Context, id uint, at time.Time,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"acknowledged_at": nil,
			"exhausted_at":    nil,
			"next_attempt_at": nil,
			"updated_at":      at,
		}).Error
}

func (r *credentialRepository) RecordAttempt(
	ctx context.Context, id uint, failure string, next *time.Time, at time.Time,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"attempts":        gorm.Expr("attempts + 1"),
			"last_error":      failure,
			"next_attempt_at": next,
			"updated_at":      at,
		}).Error
}

func (r *credentialRepository) ListDue(
	ctx context.Context, now time.Time,
) ([]entity.Credential, error) {
	var credentials []entity.Credential
	err := r.db.WithContext(ctx).
		Where("acknowledged_at IS NULL AND closed_at IS NULL AND exhausted_at IS NULL"+
			" AND next_attempt_at IS NOT NULL AND next_attempt_at <= ?", now).
		Order("order_id ASC").
		Find(&credentials).Error
	if err != nil {
		return nil, err
	}
	return credentials, nil
}

func (r *credentialRepository) ListWindowExpired(
	ctx context.Context, cutoff time.Time,
) ([]entity.Credential, error) {
	var credentials []entity.Credential
	err := r.db.WithContext(ctx).
		Where("acknowledged_at IS NULL AND closed_at IS NULL AND exhausted_at IS NULL"+
			" AND created_at <= ?", cutoff).
		Order("order_id ASC").
		Find(&credentials).Error
	if err != nil {
		return nil, err
	}
	return credentials, nil
}

func (r *credentialRepository) UpdateBoundMAC(
	ctx context.Context, id uint, mac string, at time.Time,
) error {
	return r.db.WithContext(ctx).
		Model(&entity.Credential{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"bound_mac":  mac,
			"updated_at": at,
		}).Error
}
