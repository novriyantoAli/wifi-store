package database

import (
	"context"
)

// RowExists reports whether the row behind a write that matched nothing is still
// there, so a repository can tell "the row is gone" from "the write changed
// nothing". A zero RowsAffected is not proof on its own: MySQL counts changed rows
// while PostgreSQL and SQLite count matched rows, so writing the values already
// stored reports zero on some drivers and one on others (ADR 0008).
func RowExists(ctx context.Context, db *Database, model any, id uint) (bool, error) {
	var count int64
	err := db.WithContext(ctx).Model(model).Where("id = ?", id).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
