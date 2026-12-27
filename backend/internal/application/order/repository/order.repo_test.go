package repository_test

import (
	"context"
	"testing"
	"time"

	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/order/repository"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRepo(t *testing.T) repository.OrderRepository {
	t.Helper()
	db, err := testutil.SetupTestDatabase()
	require.NoError(t, err)
	require.NoError(t, testutil.PinSQLitePool(db.DB))
	return repository.NewOrderRepository(params.Params{MainDB: db}, testutil.NewSilentLogger())
}

func newOrder(accountID uint, key string) *entity.Order {
	return &entity.Order{
		AccountID:        accountID,
		ProviderID:       7,
		ProductID:        12,
		CaptiveSessionID: "cs_01J8Z8Q3",
		BasePrice:        5000,
		Margin:           1500,
		FinalPrice:       6500,
		Status:           entity.OrderStatusPaid,
		IdempotencyKey:   key,
	}
}

func TestOrderRepository_CreateAndFindByAccountAndKey(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	order := newOrder(5, "checkout-key-1")
	require.NoError(t, repo.Create(ctx, order))
	assert.NotZero(t, order.ID)

	got, err := repo.FindByAccountAndKey(ctx, 5, "checkout-key-1")
	require.NoError(t, err)
	assert.Equal(t, order.ID, got.ID)
	assert.Equal(t, uint(7), got.ProviderID)
	assert.Equal(t, uint(12), got.ProductID)
	assert.Equal(t, "cs_01J8Z8Q3", got.CaptiveSessionID)
	assert.Equal(t, int64(5000), got.BasePrice)
	assert.Equal(t, int64(1500), got.Margin)
	assert.Equal(t, int64(6500), got.FinalPrice)
	assert.Equal(t, entity.OrderStatusPaid, got.Status)
}

func TestOrderRepository_DuplicateIdempotencyKeyRejected(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	require.NoError(t, repo.Create(ctx, newOrder(5, "checkout-key-1")))

	err := repo.Create(ctx, newOrder(5, "checkout-key-1"))
	assert.ErrorIs(t, err, repository.ErrIdempotencyKeyTaken)
}

// The unique index is (account_id, idempotency_key), not the key alone: two
// Accounts may pick the same client-generated string.
func TestOrderRepository_IdempotencyKeyIsScopedToAccount(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	first := newOrder(5, "same-key")
	require.NoError(t, repo.Create(ctx, first))
	second := newOrder(6, "same-key")
	require.NoError(t, repo.Create(ctx, second))

	gotFirst, err := repo.FindByAccountAndKey(ctx, 5, "same-key")
	require.NoError(t, err)
	assert.Equal(t, first.ID, gotFirst.ID)

	gotSecond, err := repo.FindByAccountAndKey(ctx, 6, "same-key")
	require.NoError(t, err)
	assert.Equal(t, second.ID, gotSecond.ID)
}

func TestOrderRepository_CancelIfPaidOutcomes(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	at := time.Now().UTC().Truncate(time.Second)

	paid := newOrder(5, "paid-key")
	require.NoError(t, repo.Create(ctx, paid))

	require.NoError(t, repo.CancelIfPaid(ctx, paid.ID, 5, entity.OrderStatusPaid, at))
	stored, err := repo.GetByAccountAndID(ctx, 5, paid.ID)
	require.NoError(t, err)
	assert.Equal(t, entity.OrderStatusCanceled, stored.Status)
	assert.Equal(t, at.Unix(), stored.UpdatedAt.Unix(), "the cancel stamps updated_at")

	assert.ErrorIs(t, repo.CancelIfPaid(ctx, paid.ID, 5, entity.OrderStatusPaid, at),
		repository.ErrOrderPreconditionChanged)
	assert.ErrorIs(t, repo.CancelIfPaid(ctx, paid.ID, 6, entity.OrderStatusPaid, at),
		repository.ErrOrderGone)

	dispatched := newOrder(5, "dispatched-key")
	dispatched.Status = entity.OrderStatusProvisioning
	require.NoError(t, repo.Create(ctx, dispatched))
	assert.ErrorIs(t, repo.CancelIfPaid(ctx, dispatched.ID, 5, entity.OrderStatusPaid, at),
		repository.ErrOrderPreconditionChanged)

	assert.ErrorIs(t, repo.CancelIfPaid(ctx, 999, 5, entity.OrderStatusPaid, at),
		repository.ErrOrderGone)
}

func TestOrderRepository_TimelineOrdered(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	order := newOrder(5, "timeline-key")
	require.NoError(t, repo.Create(ctx, order))

	later := time.Now().UTC().Truncate(time.Second)
	earlier := later.Add(-time.Minute)
	require.NoError(t, repo.AppendEvent(ctx, &entity.OrderEvent{
		OrderID: order.ID, Status: entity.OrderStatusProvisioning, Note: "dispatched", At: later,
	}))
	require.NoError(t, repo.AppendEvent(ctx, &entity.OrderEvent{
		OrderID: order.ID, Status: entity.OrderStatusPaid, Note: "order paid", At: earlier,
	}))

	events, err := repo.ListTimeline(ctx, order.ID)
	require.NoError(t, err)
	require.Len(t, events, 2)
	assert.Equal(t, entity.OrderStatusPaid, events[0].Status)
	assert.Equal(t, entity.OrderStatusProvisioning, events[1].Status)
}

// A foreign Account is a plain not-found, the same as a missing row: the service
// maps both to one NOT_FOUND and an Order id cannot be probed across Accounts.
func TestOrderRepository_ForeignAccountIsNotFound(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)

	order := newOrder(5, "foreign-key")
	require.NoError(t, repo.Create(ctx, order))

	got, err := repo.GetByAccountAndID(ctx, 6, order.ID)
	assert.Nil(t, got)
	assert.True(t, database.IsNotFound(err))
}
