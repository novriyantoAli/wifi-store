package database_test

import (
	"testing"

	database "vibe-ddd-golang/internal/pkg/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type schemaProbe struct {
	ID        uint   `gorm:"primaryKey"`
	AccountID uint   `gorm:"not null;index"`
	Name      string `gorm:"size:40"`
}

func (schemaProbe) TableName() string { return "schema_probes" }

// DeclaredColumns drives four column guards, so its own contract — the Go field
// names mapped through GORM's naming strategy, with the primary key included — is
// pinned here rather than inferred from those guards passing.
func TestDeclaredColumns_ReportsEveryColumn(t *testing.T) {
	columns, err := database.DeclaredColumns(&schemaProbe{})
	require.NoError(t, err)
	assert.Equal(t, []string{"id", "account_id", "name"}, columns)
}

// A model GORM cannot parse is reported, not silently treated as having no columns:
// a guard built on an empty list would pass while covering nothing.
func TestDeclaredColumns_ReportsAnUnparsableModel(t *testing.T) {
	_, err := database.DeclaredColumns(&struct{ *gorm.DB }{})
	assert.Error(t, err)
}
