package repository_test

import (
	"testing"

	"vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readOnlyOrderColumns are the Order columns no service write names: the primary
// key and the timestamps GORM maintains.
var readOnlyOrderColumns = []string{"id", "created_at", "updated_at"}

// pendingOrderColumns are declared for the next ticket rather than dropped: the
// provisioning settlement path (T-008) is the one writer failure_kind will have.
var pendingOrderColumns = []string{"failure_kind"}

// Every Order column is named by a write path, and every named writer is a real
// column. Without this, a new entity field is silently dropped by every write path
// while the whole suite stays green, and a renamed column keeps a write that can
// never match.
func TestOrderRepository_EveryOrderColumnHasAWriter(t *testing.T) {
	declared := declaredColumns(t, &entity.Order{})

	writers := []string{
		"account_id", "provider_id", "product_id", "captive_session_id",
		"base_price", "margin", "final_price", "status", "idempotency_key",
	}

	// Cancel names updated_at as well, but it is still a GORM-maintained column:
	// listing it as read-only does not hide the explicit write, it keeps the guard
	// about the entity's own facts.
	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(append(writers, readOnlyOrderColumns...), pendingOrderColumns...) {
		delete(unowned, column)
	}
	assert.Empty(t, unowned,
		"a new Order column needs a writer: add it to the writers list, give it its own "+
			"single-column write, or list it in pendingOrderColumns")

	for _, column := range writers {
		assert.Contains(t, declared, column,
			"%s is written but the Order has no such column", column)
	}
	for _, column := range pendingOrderColumns {
		assert.Contains(t, declared, column,
			"%s is reserved for T-008 but the Order has no such column", column)
	}
}

func TestOrderRepository_EveryEventColumnHasAWriter(t *testing.T) {
	declared := declaredColumns(t, &entity.OrderEvent{})

	writers := []string{"order_id", "status", "note", "at"}
	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(writers, "id") {
		delete(unowned, column)
	}
	assert.Empty(t, unowned, "a new OrderEvent column needs the event write to name it")

	for _, column := range writers {
		assert.Contains(t, declared, column,
			"%s is written but OrderEvent has no such column", column)
	}
}

func declaredColumns(t *testing.T, model any) []string {
	t.Helper()
	columns, err := testutil.DeclaredColumns(model)
	require.NoError(t, err)
	return columns
}
