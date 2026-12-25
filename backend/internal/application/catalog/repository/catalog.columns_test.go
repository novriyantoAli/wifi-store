package repository

import (
	"slices"
	"sync"
	"testing"

	"vibe-ddd-golang/internal/application/catalog/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"
)

// Every Product column has exactly one writer, and this test is what forces the
// next entity field to pick one. A new column that belongs to neither factColumns
// nor the two single-column writes would otherwise be silently dropped by every
// write path, with all other tests still green.
func TestCatalogRepository_EveryColumnHasAWriter(t *testing.T) {
	parsed, err := schema.Parse(&entity.Product{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)

	declared := make([]string, 0, len(parsed.Fields))
	for _, field := range parsed.Fields {
		declared = append(declared, field.DBName)
	}

	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(slices.Clone(factColumns),
		"status",          // ProductPatch.Status
		"margin_override", // UpdateMarginOverride
		"id",              // the primary key updates nothing
		"provider_id",     // set at creation, never rewritten
		"created_at",
		"updated_at", // GORM bumps it on every write
	) {
		delete(unowned, column)
	}

	assert.Empty(t, unowned,
		"a new Product column needs a writer: add it to factColumns, give it its own "+
			"single-column write, or list it above as read-only")
}
