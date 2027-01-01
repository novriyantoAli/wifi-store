package database

import (
	"strings"
	"testing"
)

func TestPostgresDSN(t *testing.T) {
	tests := []struct {
		name string
		cfg  *Config
		want string
	}{
		{
			name: "builds from fields",
			cfg: &Config{
				Host:     "db.internal",
				Port:     2345,
				User:     "wallet",
				Password: "secret",
				Database: "wifi_test",
				SSLMode:  "disable",
			},
			want: "host=db.internal port=2345 user=wallet password=secret dbname=wifi_test timezone=UTC sslmode=disable",
		},
		{
			name: "keeps configured timezone",
			cfg: &Config{
				Host: "h", Port: 5432, User: "u", Password: "p", Database: "d",
				SSLMode: "require", Timezone: "Asia/Jakarta",
			},
			want: "host=h port=5432 user=u password=p dbname=d timezone=Asia/Jakarta sslmode=require",
		},
		{
			name: "configured URL wins",
			cfg: &Config{
				URL:  "postgres://user:pass@localhost:5432/over?sslmode=disable",
				Host: "ignored",
			},
			want: "postgres://user:pass@localhost:5432/over?sslmode=disable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PostgresDSN(tt.cfg); got != tt.want {
				t.Fatalf("PostgresDSN() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnsurePostgresDatabaseRejectsWithoutConnecting(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *Config
		wantSub string
	}{
		{
			name:    "non-postgres driver",
			cfg:     &Config{Driver: MYSQL, Database: "test"},
			wantSub: "supports only postgres",
		},
		{
			name:    "dev URL override",
			cfg:     &Config{Driver: POSTGRES, Database: "test", URL: "postgres://x:y@h:1/z"},
			wantSub: "not --dev",
		},
		{
			name:    "database name that needs quoting",
			cfg:     &Config{Driver: POSTGRES, Database: "bad-name;"},
			wantSub: "invalid database name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			created, err := EnsurePostgresDatabase(tt.cfg)
			if err == nil || !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("EnsurePostgresDatabase() error = %v, want substring %q", err, tt.wantSub)
			}
			if created {
				t.Fatalf("EnsurePostgresDatabase() created = true on error")
			}
		})
	}
}
