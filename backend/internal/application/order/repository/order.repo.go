package repository

import (
	"context"
	"errors"
	"time"

	"vibe-ddd-golang/internal/application/order/dto"
	"vibe-ddd-golang/internal/application/order/entity"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"

	"go.uber.org/zap"
)

// ErrIdempotencyKeyTaken reports that another checkout already claimed the same
// (Account, key). The caller resolves it by re-reading the stored Order: the same
// intent is a replay, a different one is IDEMPOTENCY_CONFLICT.
var ErrIdempotencyKeyTaken = errors.New("idempotency key already used")

// ErrOrderGone reports that the Order does not exist, or does not belong to the
// calling Account. The two are deliberately indistinguishable so an Order id
// cannot be probed across Accounts.
var ErrOrderGone = errors.New("order is gone")

// ErrOrderPreconditionChanged reports that the state the service read no longer
// holds, so the conditional cancel matched nothing (AC-ORDER-014). It is an error
// rather than a silent no-op because the caller's transaction carries a refund and a
// timeline row that must not be written when the move did not land (ADR 0009). The
// service re-reads and decides whether the stored state answers the request as a
// repeat or contradicts it as a dispatch; the repository holds no transition rule of
// its own.
var ErrOrderPreconditionChanged = errors.New("order status changed")

// OrderRepository owns the Order aggregate and its timeline. It performs data
// access only: checkout and cancellation rules live in the service, which also
// owns the transaction that joins the Wallet move.
type OrderRepository interface {
	// Create inserts the Order. A collision on (account_id, idempotency_key)
	// returns ErrIdempotencyKeyTaken rather than a driver error.
	Create(ctx context.Context, order *entity.Order) error
	FindByAccountAndKey(ctx context.Context, accountID uint, key string) (*entity.Order, error)
	// GetByAccountAndID scopes the read to the owning Account, so another
	// Account's Order is NOT_FOUND, never a cross-Account read.
	GetByAccountAndID(ctx context.Context, accountID, id uint) (*entity.Order, error)
	// GetByID reads an Order without an Account scope, for the provisioning
	// paths whose caller is the Provider adapter or the internal retry sweep.
	GetByID(ctx context.Context, id uint) (*entity.Order, error)
	// GetLatestByCaptiveSessionID answers the Order a Captive Session owns, for
	// the public status read. The session id is the lookup key, so one session
	// can never address another session's Order (AC-ORDER-015).
	GetLatestByCaptiveSessionID(ctx context.Context, sessionID string) (*entity.Order, error)
	// SumPendingBasePrice totals the base price of the Provider's Orders that are
	// not yet credited, for the settlement domain's `pending` figure
	// (AC-SETTLE-002). A paid Order stays pending through provisioning and a
	// retry window that ran out, because a late acceptance can still earn it.
	SumPendingBasePrice(ctx context.Context, providerID uint) (int64, error)
	// List returns the Orders matching a normalized filter, newest first, with
	// the total count before pagination. The service supplies any Account scope,
	// so the repository cannot widen a caller's read by guessing one.
	List(ctx context.Context, filter *dto.OrderFilter) ([]entity.Order, int64, error)
	// ListTimeline returns the Order's events in the order they happened.
	ListTimeline(ctx context.Context, orderID uint) ([]entity.OrderEvent, error)
	// AppendEvent writes one timeline row. It joins the caller's transaction, so
	// the row commits with the status change it records.
	AppendEvent(ctx context.Context, event *entity.OrderEvent) error
	// CancelIfPaid moves the Order to canceled in one statement, scoped to the
	// owning Account and to the status the service read (`from`). A foreign or
	// missing row is ErrOrderGone; a zero-row write on a row that still exists is
	// ErrOrderPreconditionChanged (ADR 0008).
	CancelIfPaid(
		ctx context.Context, orderID, accountID uint, from entity.OrderStatus, at time.Time,
	) error
	// MoveStatus applies one status transition the service decided on: it writes
	// `to` while the stored status is one of `from`, and sets the failure kind when
	// failureKind is not empty. It returns whether the move landed and, when it did
	// not, the stored status, so the service can classify the miss (ADR 0008). It
	// holds no transition rule of its own.
	MoveStatus(
		ctx context.Context, orderID uint, from []entity.OrderStatus, to entity.OrderStatus,
		failureKind entity.FailureKind, at time.Time,
	) (entity.OrderStatus, bool, error)
}

type orderRepository struct {
	db     *database.Database
	logger *zap.Logger
}

func NewOrderRepository(p params.Params, logger *zap.Logger) OrderRepository {
	return &orderRepository{db: p.MainDB, logger: logger}
}

func (r *orderRepository) Create(ctx context.Context, order *entity.Order) error {
	r.logger.Info("Creating order",
		zap.Uint("account_id", order.AccountID),
		zap.Uint("product_id", order.ProductID),
		zap.Int64("final_price", order.FinalPrice))
	if err := r.db.WithContext(ctx).Create(order).Error; err != nil {
		if database.IsDuplicateKey(err) {
			return ErrIdempotencyKeyTaken
		}
		return err
	}
	return nil
}

func (r *orderRepository) FindByAccountAndKey(
	ctx context.Context, accountID uint, key string,
) (*entity.Order, error) {
	var order entity.Order
	err := r.db.WithContext(ctx).
		Where("account_id = ? AND idempotency_key = ?", accountID, key).
		First(&order).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) GetByAccountAndID(
	ctx context.Context, accountID, id uint,
) (*entity.Order, error) {
	var order entity.Order
	err := r.db.WithContext(ctx).
		Where("id = ? AND account_id = ?", id, accountID).
		First(&order).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) GetByID(ctx context.Context, id uint) (*entity.Order, error) {
	var order entity.Order
	if err := r.db.WithContext(ctx).First(&order, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) GetLatestByCaptiveSessionID(
	ctx context.Context, sessionID string,
) (*entity.Order, error) {
	var order entity.Order
	err := r.db.WithContext(ctx).
		Where("captive_session_id = ?", sessionID).
		Order("id DESC").
		First(&order).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) SumPendingBasePrice(
	ctx context.Context, providerID uint,
) (int64, error) {
	var total int64
	row := r.db.WithContext(ctx).
		Model(&entity.Order{}).
		Select("COALESCE(SUM(base_price), 0)").
		Where("provider_id = ? AND status IN ?", providerID, entity.UncreditedStatuses()).
		Row()
	if err := row.Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func (r *orderRepository) List(
	ctx context.Context, filter *dto.OrderFilter,
) ([]entity.Order, int64, error) {
	query := r.db.WithContext(ctx).Model(&entity.Order{})
	if filter.AccountID != 0 {
		query = query.Where("account_id = ?", filter.AccountID)
	}
	if filter.ProviderID != 0 {
		query = query.Where("provider_id = ?", filter.ProviderID)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Phone != "" {
		accounts := r.db.WithContext(ctx).
			Model(&userEntity.User{}).
			Select("id").
			Where("phone = ?", filter.Phone)
		query = query.Where("account_id IN (?)", accounts)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var orders []entity.Order
	err := query.
		Order("id DESC").
		Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Find(&orders).Error
	if err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

func (r *orderRepository) ListTimeline(
	ctx context.Context, orderID uint,
) ([]entity.OrderEvent, error) {
	var events []entity.OrderEvent
	err := r.db.WithContext(ctx).
		Where("order_id = ?", orderID).
		Order("at ASC, id ASC").
		Find(&events).Error
	if err != nil {
		return nil, err
	}
	return events, nil
}

func (r *orderRepository) AppendEvent(ctx context.Context, event *entity.OrderEvent) error {
	r.logger.Info("Appending order event",
		zap.Uint("order_id", event.OrderID),
		zap.String("status", event.Status.String()))
	return r.db.WithContext(ctx).Create(event).Error
}

func (r *orderRepository) CancelIfPaid(
	ctx context.Context, orderID, accountID uint, from entity.OrderStatus, at time.Time,
) error {
	r.logger.Info("Canceling order",
		zap.Uint("order_id", orderID), zap.String("from", from.String()))
	result := r.db.WithContext(ctx).
		Model(&entity.Order{}).
		Where("id = ? AND account_id = ? AND status = ?", orderID, accountID, from).
		Updates(map[string]any{
			"status":     entity.OrderStatusCanceled,
			"updated_at": at,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	return r.explainCancelMiss(ctx, orderID, accountID)
}

func (r *orderRepository) MoveStatus(
	ctx context.Context, orderID uint, from []entity.OrderStatus, to entity.OrderStatus,
	failureKind entity.FailureKind, at time.Time,
) (entity.OrderStatus, bool, error) {
	columns := map[string]any{
		"status":     to,
		"updated_at": at,
	}
	if failureKind != "" {
		columns["failure_kind"] = failureKind.String()
	}
	result := r.db.WithContext(ctx).
		Model(&entity.Order{}).
		Where("id = ? AND status IN ?", orderID, from).
		Updates(columns)
	if result.Error != nil {
		return "", false, result.Error
	}
	if result.RowsAffected > 0 {
		return to, true, nil
	}
	// The rows-affected count alone cannot say whether the Order is gone or moved
	// on, so the miss is answered from the row (ADR 0008). This read is unscoped:
	// the caller is the Provider acknowledgment path, not an Account request.
	var stored entity.Order
	err := r.db.WithContext(ctx).
		Select("status").
		First(&stored, "id = ?", orderID).Error
	if database.IsNotFound(err) {
		return "", false, ErrOrderGone
	}
	if err != nil {
		return "", false, err
	}
	return stored.Status, false, nil
}

// explainCancelMiss answers a zero-row conditional move from the row, as ADR 0009
// requires: a zero row count alone cannot say whether the Order is gone or simply
// moved on. The re-read is scoped to the owning Account, so it cannot use
// db.RowExists, and it selects only the id it needs to say which.
func (r *orderRepository) explainCancelMiss(
	ctx context.Context, orderID, accountID uint,
) error {
	var stored entity.Order
	err := r.db.WithContext(ctx).
		Select("id").
		Where("id = ? AND account_id = ?", orderID, accountID).
		First(&stored).Error
	if database.IsNotFound(err) {
		return ErrOrderGone
	}
	if err != nil {
		return err
	}
	return ErrOrderPreconditionChanged
}
