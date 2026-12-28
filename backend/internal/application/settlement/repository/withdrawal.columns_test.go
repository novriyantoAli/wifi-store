package repository_test

import (
	"testing"

	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	database "vibe-ddd-golang/internal/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// readOnlyWithdrawalColumns are the columns no write names: the primary key and
// the timestamps GORM maintains.
var readOnlyWithdrawalColumns = []string{"id", "created_at", "updated_at"}

// Every column the withdrawal table declares is written by a path, and every
// writer names a real column. Without this, a new entity field is silently
// dropped while the suite stays green, and a renamed column keeps a write that
// can never match.
func TestWithdrawalRepository_EveryColumnHasAWriter(t *testing.T) {
	declared, err := database.DeclaredColumns(&settlementEntity.Withdrawal{})
	require.NoError(t, err)

	writers := []string{
		"provider_id", "amount", "status", "requested_by",
		"decided_by", "decided_at", "idempotency_key",
	}

	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(writers, readOnlyWithdrawalColumns...) {
		delete(unowned, column)
	}
	assert.Empty(t, unowned,
		"a new Withdrawal column needs a writer: add it to the writers list or give it "+
			"its own write with the ticket that writes it")

	for _, column := range writers {
		assert.Contains(t, declared, column,
			"%s is written but the Withdrawal has no such column", column)
	}
}

func TestWithdrawalClaimRepository_EveryColumnHasAWriter(t *testing.T) {
	declared, err := database.DeclaredColumns(&settlementEntity.WithdrawalClaim{})
	require.NoError(t, err)

	writers := []string{"withdrawal_id", "ledger_entry_id"}
	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(writers, "id", "created_at") {
		delete(unowned, column)
	}
	assert.Empty(t, unowned,
		"a new WithdrawalClaim column needs a writer: add it to the writers list")

	for _, column := range writers {
		assert.Contains(t, declared, column,
			"%s is written but the WithdrawalClaim has no such column", column)
	}
}
