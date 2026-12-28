package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"

	authEntity "vibe-ddd-golang/internal/application/auth/entity"
	catalogEntity "vibe-ddd-golang/internal/application/catalog/entity"
	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	"vibe-ddd-golang/internal/application/payment/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	provisioningEntity "vibe-ddd-golang/internal/application/provisioning/entity"
	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	database "vibe-ddd-golang/internal/pkg/db"

	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	// "pgx" backs the dedicated advisory-lock connection; the pool the tests use
	// is GORM's.
	_ "github.com/jackc/pgx/v5/stdlib"
)

// PostgresDSNEnv selects the database behind the test harness. Unset — the
// default, and what CI's test job does — keeps every test on in-memory SQLite.
// Set it to a disposable PostgreSQL and the same harness runs there instead.
//
// The switch exists because SQLite ignores `SELECT ... FOR UPDATE` and has no
// partial unique indexes, so row-lock and index semantics can only be proved on
// real PostgreSQL. The schema on this path comes from the committed Atlas
// migrations (`make migrate-apply`), never from AutoMigrate: that way the suite
// checks the migrations instead of GORM's struct tags.
const PostgresDSNEnv = "TEST_POSTGRES_DSN"

// testTables lists the tables the harness owns, children before parents.
var testTables = []string{
	"withdrawal_claims", "withdrawals",
	"credentials",
	"order_events", "orders",
	"captive_sessions",
	"ledger_entries", "topups", "adjustments",
	"products", "provider_members", "providers",
	"refresh_tokens", "otp_challenges", "payments", "users",
}

// testAdvisoryLockKey is the session advisory lock every Postgres test process
// takes ("WIST"). Recipe: 0x57495 3D1... spelled out below so a stray grep finds it.
const testAdvisoryLockKey int64 = 0x57495354

// OnPostgres reports whether this process runs its tests against PostgreSQL
// rather than the default in-memory SQLite.
func OnPostgres() bool {
	return os.Getenv(PostgresDSNEnv) != ""
}

func testGormConfig() *gorm.Config {
	return &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
		// Mirror db.Setup: callers rely on gorm.ErrDuplicatedKey.
		TranslateError: true,
	}
}

// SetupTestDB creates the database behind SetupTestDatabase: PostgreSQL when
// PostgresDSNEnv names one, in-memory SQLite otherwise.
func SetupTestDB() (*gorm.DB, error) {
	if dsn := os.Getenv(PostgresDSNEnv); dsn != "" {
		return setupPostgresTestDB(dsn)
	}
	return setupSQLiteTestDB()
}

func setupSQLiteTestDB() (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open(":memory:"), testGormConfig())
	if err != nil {
		return nil, err
	}

	// SQLite has no committed migrations in this environment, so the harness
	// builds the schema from the registered entities.
	err = db.AutoMigrate(
		&userEntity.User{},
		&entity.Payment{},
		&authEntity.RefreshToken{},
		&authEntity.OTPChallenge{},
		&providerEntity.Provider{},
		&providerEntity.ProviderMember{},
		&catalogEntity.Product{},
		&walletEntity.LedgerEntry{},
		&walletEntity.TopUp{},
		&walletEntity.Adjustment{},
		&storeEntity.CaptiveSession{},
		&orderEntity.Order{},
		&orderEntity.OrderEvent{},
		&provisioningEntity.Credential{},
		&settlementEntity.Withdrawal{},
		&settlementEntity.WithdrawalClaim{},
	)
	if err != nil {
		return nil, err
	}

	return db, nil
}

var sharedPostgres struct {
	once sync.Once
	db   *gorm.DB
	lock *sql.Conn // holds the cross-process advisory lock until the process exits
	err  error
}

// testPoolLimits is what the harness re-asserts before handing out the shared
// handle: small enough to stay clear of a default server's connection slots.
const (
	testMaxOpenConns = 8
	testMaxIdleConns = 2
)

// setupPostgresTestDB returns the process-wide PostgreSQL handle, emptied. One
// shared pool keeps a suite of this size from exhausting the server's connection
// slots; nothing runs t.Parallel, so truncating on every call is enough isolation.
func setupPostgresTestDB(dsn string) (*gorm.DB, error) {
	sharedPostgres.once.Do(func() {
		sharedPostgres.db, sharedPostgres.err = openPostgresTestDB(dsn)
	})
	if sharedPostgres.err != nil {
		return nil, sharedPostgres.err
	}

	if sqlDB, err := sharedPostgres.db.DB(); err == nil {
		// A test may narrow the pool to pin a single connection; restore the
		// harness's own limits so the next test is not starved by it.
		sqlDB.SetMaxOpenConns(testMaxOpenConns)
		sqlDB.SetMaxIdleConns(testMaxIdleConns)
	}

	if err := CleanDB(sharedPostgres.db); err != nil {
		return nil, fmt.Errorf("%s: reset test tables: %w", PostgresDSNEnv, err)
	}
	return sharedPostgres.db, nil
}

func openPostgresTestDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), testGormConfig())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", PostgresDSNEnv, err)
	}

	if err := requireMigratedSchema(db); err != nil {
		return nil, err
	}

	if err := lockTestDatabase(dsn); err != nil {
		return nil, err
	}

	return db, nil
}

// lockTestDatabase serialises test packages against the one shared PostgreSQL.
// `go test ./...` runs packages in parallel processes, while SQLite gave each of
// them its own private :memory: database. Without this lock one package's TRUNCATE
// would delete rows another is asserting on. A session advisory lock keeps the
// harness's promise — SetupTestDatabase hands back an empty database — without
// callers having to remember `-p 1`. Nothing runs t.Parallel, so the lock does not
// need to be re-entrant within a process.
func lockTestDatabase(dsn string) error {
	// A dedicated single-connection pool, deliberately not the tests' pool: tests
	// resize that one (some pin it to one connection), and a connection parked
	// here would starve them.
	lockDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("%s: open lock connection: %w", PostgresDSNEnv, err)
	}
	lockDB.SetMaxOpenConns(1)
	lockDB.SetMaxIdleConns(1)

	conn, err := lockDB.Conn(context.Background())
	if err != nil {
		_ = lockDB.Close()
		return fmt.Errorf("%s: reserve lock connection: %w", PostgresDSNEnv, err)
	}

	if _, err := conn.ExecContext(context.Background(),
		"SELECT pg_advisory_lock($1)", testAdvisoryLockKey,
	); err != nil {
		_ = conn.Close()
		_ = lockDB.Close()
		return fmt.Errorf("%s: take test advisory lock: %w", PostgresDSNEnv, err)
	}

	sharedPostgres.lock = conn
	return nil
}

// requireMigratedSchema fails fast, and says what to do, when PostgresDSNEnv
// points at a database the migrations have not touched. Otherwise the miss shows
// up as an unrelated-looking repository error inside whichever test runs first.
func requireMigratedSchema(db *gorm.DB) error {
	for _, table := range testTables {
		if db.Migrator().HasTable(table) {
			continue
		}
		return fmt.Errorf(
			"%s points at a database without the service schema (missing table %q): "+
				"run `make migrate-apply` against it first",
			PostgresDSNEnv, table,
		)
	}
	return nil
}

// SetupTestDatabase wraps the harness database in the *db.Database type that
// repositories inject via params.Params.MainDB. cursorCrypto stays nil (unused by
// the example repositories).
func SetupTestDatabase() (*database.Database, error) {
	gdb, err := SetupTestDB()
	if err != nil {
		return nil, err
	}
	return &database.Database{DB: gdb}, nil
}

// PinSQLitePool caps the pool at one connection while the harness runs on SQLite,
// whose in-memory database lives per connection: without the pin the schema is
// invisible to every other connection, so a test sees an empty database.
//
// On PostgreSQL the call is a no-op on purpose. There, a pin would serialise the
// very goroutines a concurrency test wants to race — the test would still pass
// while proving only the row-count guard, never the race itself.
func PinSQLitePool(gormDB *gorm.DB) error {
	if gormDB.Dialector.Name() != "sqlite" {
		return nil
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return err
	}

	sqlDB.SetMaxOpenConns(1)
	return nil
}

// CleanDB removes every row from the tables the harness owns.
func CleanDB(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		// RESTART IDENTITY rewinds the sequences too, so a test never inherits
		// another test's generated ids; CASCADE covers tables added later.
		return db.Exec("TRUNCATE TABLE " + strings.Join(testTables, ", ") +
			" RESTART IDENTITY CASCADE").Error
	}

	// Delete in reverse order of dependencies
	for _, table := range testTables {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			return err
		}
	}
	return nil
}
