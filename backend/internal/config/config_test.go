package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vibe-ddd-golang/internal/common/enum"
)

func withTempConfigDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir temp config dir: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldDir); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}
	})
	return dir
}

func TestNewConfigRequiresExplicitRequiredFields(t *testing.T) {
	withTempConfigDir(t)

	_, err := NewConfig()
	if err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("expected required config validation error, got %v", err)
	}
}

func TestNewConfigMapsDefaultsFromStructTags(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if cfg.App.Environment != enum.DEVELOPMENT {
		t.Fatalf("expected default app environment, got %q", cfg.App.Environment)
	}
	if cfg.Server.Port != 8080 {
		t.Fatalf("expected default api port, got %d", cfg.Server.Port)
	}
	if cfg.Database.Port != 5432 {
		t.Fatalf("expected default database port, got %d", cfg.Database.Port)
	}
	if cfg.Database.Driver != DatabaseDriverPostgres {
		t.Fatalf("expected postgres database driver, got %q", cfg.Database.Driver)
	}
	if cfg.Migration.MigrationsDir != "migrations" {
		t.Fatalf("expected default migrations dir, got %q", cfg.Migration.MigrationsDir)
	}
}

func TestNewConfigReadsEnvironmentWithoutConfigFile(t *testing.T) {
	withTempConfigDir(t)
	t.Setenv("APP_NAME", "env-service")
	t.Setenv("DATABASE_DRIVER", "postgres")
	t.Setenv("DATABASE_HOST", "db.internal")
	t.Setenv("DATABASE_PORT", "5544")
	t.Setenv("DATABASE_USER", "env-user")
	t.Setenv("DATABASE_DB_NAME", "env-db")

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if cfg.App.Name != "env-service" {
		t.Fatalf("expected APP_NAME override, got %q", cfg.App.Name)
	}
	if cfg.Database.Host != "db.internal" || cfg.Database.Port != 5544 {
		t.Fatalf("expected DATABASE_HOST/PORT overrides, got %s:%d", cfg.Database.Host, cfg.Database.Port)
	}
	if cfg.Database.User != "env-user" || cfg.Database.DBName != "env-db" {
		t.Fatalf("expected DATABASE_USER/DB_NAME overrides, got %s/%s", cfg.Database.User, cfg.Database.DBName)
	}
}

func TestNewConfigNormalizesTaggedFields(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang
  environment: " PRODUCTION "

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db

logger:
  level: " DEBUG "
  format: " JSON "

auth:
  jwt_secret: "a-production-only-secret-value"

marketplace:
  credential_key: "a-production-credential-key-value-32chars"

`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if cfg.App.Environment != enum.PRODUCTION {
		t.Fatalf("expected normalized app environment, got %q", cfg.App.Environment)
	}
	if cfg.Logger.Level != enum.LogLevelDebug {
		t.Fatalf("expected normalized logger level, got %q", cfg.Logger.Level)
	}
	if cfg.Logger.Format != enum.LogFormatJSON {
		t.Fatalf("expected normalized logger format, got %q", cfg.Logger.Format)
	}
}

func TestNewConfigRejectsDevJWTSecretInProduction(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang
  environment: production

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db

auth:
  jwt_secret: "dev-only-insecure-jwt-secret-change-me"

`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	if _, err := NewConfig(); err == nil {
		t.Fatal("expected NewConfig() to reject the development JWT secret in production")
	}
}

func TestNewConfigRejectsInvalidEnvironmentEnum(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang
  environment: invalid

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	_, err := NewConfig()
	if err == nil || !strings.Contains(err.Error(), "enum") {
		t.Fatalf("expected enum validation error, got %v", err)
	}
}

func TestNewConfigAcceptsValidEnvironmentEnum(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang
  environment: staging

database:
  driver: mysql
  host: localhost
  user: postgres
  db_name: vibe_db
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if cfg.App.Environment != enum.STAGING {
		t.Fatalf("expected staging environment, got %q", cfg.App.Environment)
	}
	if cfg.Database.Driver != DatabaseDriverMySQL {
		t.Fatalf("expected mysql database driver, got %q", cfg.Database.Driver)
	}
}

func TestNewConfigRejectsInvalidDatabaseDriverEnum(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang

database:
  driver: sqlite
  host: localhost
  user: postgres
  db_name: vibe_db
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	_, err := NewConfig()
	if err == nil || !strings.Contains(err.Error(), "enum") {
		t.Fatalf("expected enum validation error, got %v", err)
	}
}

func TestNewConfigRejectsInvalidLoggerEnums(t *testing.T) {
	dir := withTempConfigDir(t)
	content := `app:
  name: vibe-ddd-golang

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db

logger:
  level: trace
  format: xml
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}

	_, err := NewConfig()
	if err == nil || !strings.Contains(err.Error(), "enum") {
		t.Fatalf("expected enum validation error, got %v", err)
	}
}

func writeConfig(t *testing.T, content string) {
	t.Helper()

	dir := withTempConfigDir(t)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config.yaml: %v", err)
	}
}

// The marketplace provisional defaults are business knobs the domain tickets
// read; NewConfig must supply every one of them without a marketplace block.
func TestNewConfigMarketplaceDefaults(t *testing.T) {
	writeConfig(t, `app:
  name: vibe-ddd-golang

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db
`)

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"credential_key", cfg.Marketplace.CredentialKey, DefaultDevCredentialKey},
		{"captive_session_ttl", cfg.Marketplace.CaptiveSessionTTL, 30 * time.Minute},
		{"rebind_budget", cfg.Marketplace.RebindBudget, 2},
		{"topup_ttl", cfg.Marketplace.TopUpTTL, 15 * time.Minute},
		{"topup_min_amount", cfg.Marketplace.TopUpMinAmount, int64(5000)},
		{"topup_max_amount", cfg.Marketplace.TopUpMaxAmount, int64(2000000)},
		{"adjustment_cap", cfg.Marketplace.AdjustmentCap, int64(250000)},
		{"provisioning_retry_window", cfg.Marketplace.ProvisioningRetryWindow, 24 * time.Hour},
		{"provisioning_retry_interval", cfg.Marketplace.ProvisioningRetryInterval, 30 * time.Second},
		{"provider_hold", cfg.Marketplace.ProviderHold, 7 * 24 * time.Hour},
		{"withdrawal_threshold", cfg.Marketplace.WithdrawalThreshold, int64(100000)},
		{"margin_min", cfg.Marketplace.MarginMin, int64(0)},
		{"margin_max", cfg.Marketplace.MarginMax, int64(100000)},
		{"status_poll_interval", cfg.Marketplace.StatusPollInterval, 3 * time.Second},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("marketplace.%s = %v, want %v", check.name, check.got, check.want)
		}
	}
}

func TestNewConfigMarketplaceEnvironmentOverrides(t *testing.T) {
	writeConfig(t, `app:
  name: vibe-ddd-golang

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db
`)
	t.Setenv("MARKETPLACE_CAPTIVE_SESSION_TTL", "45m")
	t.Setenv("MARKETPLACE_REBIND_BUDGET", "5")
	t.Setenv("MARKETPLACE_WITHDRAWAL_THRESHOLD", "250000")
	t.Setenv("MARKETPLACE_TRIPAY_PRIVATE_KEY", "private-key-from-env")

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if cfg.Marketplace.CaptiveSessionTTL != 45*time.Minute {
		t.Errorf("captive_session_ttl = %v, want 45m", cfg.Marketplace.CaptiveSessionTTL)
	}
	if cfg.Marketplace.RebindBudget != 5 {
		t.Errorf("rebind_budget = %d, want 5", cfg.Marketplace.RebindBudget)
	}
	if cfg.Marketplace.WithdrawalThreshold != 250000 {
		t.Errorf("withdrawal_threshold = %d, want 250000", cfg.Marketplace.WithdrawalThreshold)
	}
	if cfg.Marketplace.TripayPrivateKey != "private-key-from-env" {
		t.Errorf("tripay_private_key = %q, want env value", cfg.Marketplace.TripayPrivateKey)
	}
}

// ADR 0005 / design: the credential key must not be the development default in
// production, exactly like the JWT secret.
func TestNewConfigRejectsDevCredentialKeyInProduction(t *testing.T) {
	writeConfig(t, `app:
  name: vibe-ddd-golang
  environment: production

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db

auth:
  jwt_secret: "a-production-only-secret-value"
`)

	_, err := NewConfig()
	if err == nil || !strings.Contains(err.Error(), "marketplace.credential_key") {
		t.Fatalf("expected production credential_key validation error, got %v", err)
	}
}

func TestNewConfigAcceptsProductionCredentialKey(t *testing.T) {
	writeConfig(t, `app:
  name: vibe-ddd-golang
  environment: production

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db

auth:
  jwt_secret: "a-production-only-secret-value"

marketplace:
  credential_key: "a-production-credential-key-value-32chars"
`)

	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if cfg.Marketplace.CredentialKey != "a-production-credential-key-value-32chars" {
		t.Fatalf("credential_key = %q, want configured value", cfg.Marketplace.CredentialKey)
	}
}

func TestNewConfigRejectsInvertedMarketplaceBounds(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name: "top-up bounds",
			content: `marketplace:
  topup_min_amount: 10000
  topup_max_amount: 5000
`,
			want: "topup_max_amount",
		},
		{
			name: "margin bounds",
			content: `marketplace:
  margin_min: 5000
  margin_max: 1000
`,
			want: "margin_max",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writeConfig(t, `app:
  name: vibe-ddd-golang

database:
  driver: postgres
  host: localhost
  user: postgres
  db_name: vibe_db

`+tt.content)

			_, err := NewConfig()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error mentioning %q, got %v", tt.want, err)
			}
		})
	}
}
