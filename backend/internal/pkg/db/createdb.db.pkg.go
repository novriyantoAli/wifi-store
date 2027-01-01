package database

import (
	"fmt"
	"regexp"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var databaseNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// EnsurePostgresDatabase creates cfg.Database on the configured PostgreSQL server
// when it does not exist yet and reports whether this call created it. It connects
// through the maintenance database, so a disposable TEST_POSTGRES_DSN database
// takes one command even on a machine without psql.
func EnsurePostgresDatabase(cfg *Config) (bool, error) {
	if cfg.Driver != POSTGRES {
		return false, fmt.Errorf("--create-db supports only postgres, got %s", cfg.Driver)
	}
	if cfg.URL != "" {
		return false, fmt.Errorf("--create-db uses database.* / DATABASE_* configuration, not --dev")
	}
	if !databaseNamePattern.MatchString(cfg.Database) {
		return false, fmt.Errorf(
			"invalid database name %q: use letters, digits, and underscores", cfg.Database,
		)
	}

	maintenance := *cfg
	maintenance.Database = "postgres"
	db, err := gorm.Open(postgres.Open(PostgresDSN(&maintenance)), &gorm.Config{})
	if err != nil {
		return false, fmt.Errorf("failed to connect to the PostgreSQL maintenance database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return false, fmt.Errorf("failed to get database instance: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	var exists bool
	if err := sqlDB.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, cfg.Database,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("failed to read pg_database: %w", err)
	}
	if exists {
		return false, nil
	}
	if _, err := sqlDB.Exec(`CREATE DATABASE "` + cfg.Database + `"`); err != nil {
		return false, fmt.Errorf("failed to create database %s: %w", cfg.Database, err)
	}
	return true, nil
}
