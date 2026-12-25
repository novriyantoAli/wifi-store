package database_test

import (
	"context"
	"testing"

	database "vibe-ddd-golang/internal/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A write that matched no row asks this instead of trusting the affected count, so it
// has to answer the two cases it exists for: the row is gone, and the row is still
// there. The second is why it exists at all — a write of the values already stored
// reports zero affected rows on a driver that counts changed rows (ADR 0008).
func TestRowExists_TellsAMissingRowFromAStoredOne(t *testing.T) {
	ctx := context.Background()
	db := newDatabase(t)

	require.NoError(t, db.DB.Create(&seamRow{ID: 7, Name: "present"}).Error)

	exists, err := database.RowExists(ctx, db, &seamRow{}, 7)
	require.NoError(t, err)
	assert.True(t, exists, "a row that is still there must be reported as present")

	exists, err = database.RowExists(ctx, db, &seamRow{}, 99)
	require.NoError(t, err)
	assert.False(t, exists, "a missing row must not be reported as present")
}
