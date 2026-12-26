package repository

import (
	"slices"
	"testing"

	database "vibe-ddd-golang/internal/pkg/db"

	"vibe-ddd-golang/internal/application/provider/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// Every Provider column is named by a write path, and every named writer is a real
// column. Without this, dropping a delete from decisionColumns or a switch from
// switchColumns fails nothing at all. It cannot prove a column has only one
// writer: two write lists naming the same column would still pass.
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
	columns, err := database.DeclaredColumns(&entity.Provider{})
	require.NoError(t, err)
	return columns
}
