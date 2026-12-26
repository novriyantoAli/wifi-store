package repository

import (
	"testing"

	database "vibe-ddd-golang/internal/pkg/db"

	"vibe-ddd-golang/internal/application/catalog/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readOnlyProductColumns are the Product columns no service write names: the
// primary key, the owner set at creation, and the timestamps GORM maintains.
var readOnlyProductColumns = []string{"id", "provider_id", "created_at", "updated_at"}

// Every Product column is named by a write path, and every named writer is a real
// column. Without this, a new entity field is silently dropped by every write path
// while the whole suite stays green, and a renamed column keeps a write that can
// never match. It cannot prove a column has only one writer: two patch fields
// naming the same column would still pass.
func TestCatalogRepository_EveryColumnHasAWriter(t *testing.T) {
	declared := productColumns(t)

	// Every column the patch type can name, plus the Admin-owned margin column.
	writers := ProductPatch{
		Name: true, Specifications: true, ProfileRef: true, BasePrice: true, Status: true,
	}.columns()
	writers = append(writers, marginOverrideColumn)

	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(writers, readOnlyProductColumns...) {
		delete(unowned, column)
	}
	assert.Empty(t, unowned,
		"a new Product column needs a writer: add it to ProductPatch.columns, give it its own "+
			"single-column write, or list it in readOnlyProductColumns")

	for _, column := range writers {
		assert.Contains(t, declared, column,
			"%s is written but the Product has no such column", column)
	}
}

func productColumns(t *testing.T) []string {
	t.Helper()
	columns, err := database.DeclaredColumns(&entity.Product{})
	require.NoError(t, err)
	return columns
}
