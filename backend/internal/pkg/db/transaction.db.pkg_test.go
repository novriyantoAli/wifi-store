package database_test

import (
	"context"
	"errors"
	"testing"

	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type seamRow struct {
	ID   uint `gorm:"primaryKey"`
	Name string
}

func (seamRow) TableName() string { return "seam_rows" }

func newDatabase(t *testing.T) *database.Database {
	t.Helper()
	gormDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger:         logger.Default.LogMode(logger.Silent),
		TranslateError: true,
	})
	require.NoError(t, err)

	// SQLite's in-memory database is per connection: one connection keeps the
	// transaction and the assertions looking at the same data.
	require.NoError(t, testutil.PinSQLitePool(gormDB))

	require.NoError(t, gormDB.AutoMigrate(&seamRow{}))
	return &database.Database{DB: gormDB}
}

func countRows(t *testing.T, db *database.Database) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.DB.Model(&seamRow{}).Count(&n).Error)
	return n
}

func TestTransaction_CommitsOnNil(t *testing.T) {
	db := newDatabase(t)

	err := db.Transaction(context.Background(), func(ctx context.Context) error {
		return db.WithContext(ctx).Create(&seamRow{Name: "kept"}).Error
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), countRows(t, db))
}

func TestTransaction_RollsBackOnError(t *testing.T) {
	db := newDatabase(t)
	sentinel := errors.New("boom")

	err := db.Transaction(context.Background(), func(ctx context.Context) error {
		require.NoError(t, db.WithContext(ctx).Create(&seamRow{Name: "discarded"}).Error)
		return sentinel
	})
	assert.ErrorIs(t, err, sentinel)
	assert.Equal(t, int64(0), countRows(t, db))
}

func TestTransaction_JoinsAmbientTransaction(t *testing.T) {
	db := newDatabase(t)
	sentinel := errors.New("inner boom")

	err := db.Transaction(context.Background(), func(ctx context.Context) error {
		require.NoError(t, db.WithContext(ctx).Create(&seamRow{Name: "outer"}).Error)

		// A nested call must not commit on its own; its error has to undo the
		// outer transaction as well.
		innerErr := db.Transaction(ctx, func(ctx context.Context) error {
			require.NoError(t, db.WithContext(ctx).Create(&seamRow{Name: "inner"}).Error)
			return sentinel
		})
		require.ErrorIs(t, innerErr, sentinel)
		return innerErr
	})

	assert.ErrorIs(t, err, sentinel)
	assert.Equal(t, int64(0), countRows(t, db))
}

func TestTransaction_OutsideTransactionWritesImmediately(t *testing.T) {
	db := newDatabase(t)

	require.NoError(t, db.WithContext(context.Background()).Create(&seamRow{Name: "direct"}).Error)
	assert.Equal(t, int64(1), countRows(t, db))
}

func TestTransaction_NilContextDoesNotPanic(t *testing.T) {
	db := newDatabase(t)

	// context.Context is an interface; a nil value must not crash the seam.
	var ctx context.Context
	require.NoError(t, db.Transaction(ctx, func(inner context.Context) error {
		return db.WithContext(inner).Create(&seamRow{Name: "from-nil"}).Error
	}))
	assert.Equal(t, int64(1), countRows(t, db))
}
