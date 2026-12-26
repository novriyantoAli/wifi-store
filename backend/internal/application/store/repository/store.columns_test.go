package repository

import (
	"testing"

	database "vibe-ddd-golang/internal/pkg/db"

	"vibe-ddd-golang/internal/application/store/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// createCaptiveSessionColumns is what Create inserts: every column but updated_at,
// which the re-bind write owns because it is the only write that happens after the
// row exists.
var createCaptiveSessionColumns = []string{
	"id", "provider_id", "portal_runtime", "user_agent",
	"client_mac", "client_ip", "rebinds", "expires_at", "created_at",
}

// rebindCaptiveSessionColumns is the SET list of Rebind: the address and the
// counter move together, plus the timestamp.
var rebindCaptiveSessionColumns = []string{"client_mac", "client_ip", "rebinds", "updated_at"}

// readOnlyCaptiveSessionColumns are the columns Rebind does not touch. They are
// still written once, at creation — the test asserts that too, so "read-only" here
// means "fixed after creation", not "nobody ever names it".
var readOnlyCaptiveSessionColumns = []string{
	"id", "provider_id", "user_agent", "expires_at", "created_at",
}

// Every CaptiveSession column is named by a write path, and every named writer is
// a real column. Without this, a new entity field is silently dropped by every
// write while the whole suite stays green, and a renamed column keeps a write that
// can never match. It cannot prove a column has exactly one writer: two write
// paths naming the same column would still pass.
func TestCaptiveSessionRepository_EveryColumnHasAWriter(t *testing.T) {
	declared := captiveSessionColumns(t)
	written := append(append([]string{}, createCaptiveSessionColumns...),
		rebindCaptiveSessionColumns...)

	unowned := make(map[string]bool, len(declared))
	for _, column := range declared {
		unowned[column] = true
	}
	for _, column := range append(written, readOnlyCaptiveSessionColumns...) {
		delete(unowned, column)
	}
	assert.Empty(t, unowned,
		"a new CaptiveSession column needs a writer: add it to createCaptiveSessionColumns "+
			"or rebindCaptiveSessionColumns, or list it in readOnlyCaptiveSessionColumns")

	for _, column := range written {
		assert.Contains(t, declared, column,
			"%s is written but the CaptiveSession has no such column", column)
	}
	// A column called read-only because creation writes it must actually be in the
	// create list, or it would be covered by a list that does not exist.
	for _, column := range readOnlyCaptiveSessionColumns {
		assert.Contains(t, createCaptiveSessionColumns, column,
			"%s is fixed after creation, so Create must be the write that sets it", column)
	}
}

func captiveSessionColumns(t *testing.T) []string {
	t.Helper()
	columns, err := database.DeclaredColumns(&entity.CaptiveSession{})
	require.NoError(t, err)
	return columns
}
