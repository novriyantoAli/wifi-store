package infrastructure

import (
	"testing"

	"vibe-ddd-golang/internal/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The auth feature releases a deleted account's phone through a partial unique
// index; MySQL cannot express it, so the service must fail fast instead of
// serving the squatted-number bug.
func TestNewDatabases_RejectsMySQL(t *testing.T) {
	cfg := &config.Config{}
	cfg.Database.Driver = config.DatabaseDriverMySQL

	_, err := NewDatabases(nil, cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "partial unique index")
}
