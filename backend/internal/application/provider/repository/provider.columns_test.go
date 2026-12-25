package repository

import (
	"slices"
	"sync"
	"testing"

	"vibe-ddd-golang/internal/application/provider/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"
)

// switchColumns are the two switches UpdateSwitches writes, and marginColumn is the
// Admin margin's own write.
var switchColumns = []string{"sales_suspended", "settlement_frozen"}

const marginColumn = "margin"

// readOnlyProviderColumns are the Provider columns no Admin operation rewrites:
// the identity and bank details recorded at application, plus the timestamps.
var readOnlyProviderColumns = []string{
	"id", "key", "name", "legal_name", "owner_user_id", "bank_name",
	"bank_account_number", "bank_account_holder", "contact_phone",
	"adapter_kind", "adapter_endpoint", "provisioning_token_hash", "created_at", "updated_at",
}

// Every Provider column has exactly one writer, and every named writer is a real
// column. Without this, dropping a delete from decisionColumns or a switch from
// switchColumns fails nothing at all.
func TestProviderRepository_EveryColumnHasAWriter(t *testing.T) {
	declared := providerColumns(t)

	writers := slices.Concat(decisionColumns, switchColumns, []string{marginColumn})

	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(writers, readOnlyProviderColumns...) {
		delete(unowned, column)
	}
	assert.Empty(t, unowned,
		"a new Provider column needs a writer: add it to decisionColumns, give it its own "+
			"single-column write, or list it in readOnlyProviderColumns")

	for _, column := range writers {
		assert.Contains(t, declared, column,
			"%s is written but the Provider has no such column", column)
	}
}

func providerColumns(t *testing.T) []string {
	t.Helper()
	parsed, err := schema.Parse(&entity.Provider{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)

	columns := make([]string, 0, len(parsed.Fields))
	for _, field := range parsed.Fields {
		columns = append(columns, field.DBName)
	}
	return columns
}
