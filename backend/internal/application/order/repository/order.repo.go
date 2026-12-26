package repository

import (
	"context"
	"errors"
	"time"

	"vibe-ddd-golang/internal/application/order/entity"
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

// ErrOrderCancelled reports that the conditional cancel found the Order already in
// the target state, because another cancel reached it first. It is an error rather
// than a silent no-op because the caller's transaction carries a refund and a
// timeline row that must not be written when the move did not land (ADR 0008,
// `catalog.missOutcome`'s facts-with-status case).
var ErrOrderCancelled = errors.New("order already cancelled")

// ErrOrderPreconditionChanged reports that the state the service read no longer
// holds, so the conditional cancel matched nothing (AC-ORDER-014). The service
// re-reads and decides whether the stored state answers the request or contradicts
// it; the repository holds no transition rule of its own (ADR 0008).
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
	// ListTimeline returns the Order's events in the order they happened.
	ListTimeline(ctx context.Context, orderID uint) ([]entity.OrderEvent, error)
	// AppendEvent writes one timeline row. It joins the caller's transaction, so
	// the row commits with the status change it records.
	AppendEvent(ctx context.Context, event *entity.OrderEvent) error
	// CancelIfPaid moves the Order to cancelled in one statement, scoped to the
	// owning Account and to the status the service read (`from`). A foreign or
	// missing row is ErrOrderGone; a zero-row write on a row that still exists is
	// answered from the stored status by cancelMissOutcome (ADR 0008).
	CancelIfPaid(
		ctx context.Context, orderID, accountID uint, from entity.OrderStatus, at time.Time,
	) error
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
			"status":     entity.OrderStatusCancelled,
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

// explainCancelMiss answers a zero-row conditional move from the row, as ADR 0008
// requires: a zero row count alone cannot say whether the Order is gone or simply
// moved on, because drivers disagree about what it counts.
func (r *orderRepository) explainCancelMiss(
	ctx context.Context, orderID, accountID uint,
) error {
	var stored entity.Order
	err := r.db.WithContext(ctx).
		Select("id", "status").
		Where("id = ? AND account_id = ?", orderID, accountID).
		First(&stored).Error
	if database.IsNotFound(err) {
		return ErrOrderGone
	}
	if err != nil {
		return err
	}
	return cancelMissOutcome(stored.Status)
}

// cancelMissOutcome decides what a zero-row conditional move means once the row is
// known to still exist. Both answers are errors rather than a no-op, for the reason
// `catalog.missOutcome` gives for a statement that carries facts beside a status:
// this move's statement carries `updated_at` too, and the caller writes the refund
// and the timeline row after it, so a nil would let those land on a move that did
// not happen. The service turns the answer into 200 (a repeat) or 409 (dispatched);
// the repository decides none of that.
func cancelMissOutcome(stored entity.OrderStatus) error {
	if stored == entity.OrderStatusCancelled {
		return ErrOrderCancelled
	}
	return ErrOrderPreconditionChanged
}
