package repository

import (
	"sync"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"
)

// readOnlyProductColumns are the Product columns no service write names: the
// primary key, the owner set at creation, and the timestamps GORM maintains.
var readOnlyProductColumns = []string{"id", "provider_id", "created_at", "updated_at"}

// Every Product column has exactly one writer, and every named writer is a real
// column. Without this, a new entity field is silently dropped by every write path
// while the whole suite stays green, and a renamed column keeps a write that can
// never match.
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
	parsed, err := schema.Parse(&entity.Product{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)

	columns := make([]string, 0, len(parsed.Fields))
	for _, field := range parsed.Fields {
		columns = append(columns, field.DBName)
	}
	return columns
}
