package config

import (
	"errors"
	"reflect"
	"strings"
	"time"

	"vibe-ddd-golang/internal/common/enum"
	"vibe-ddd-golang/internal/pkg/validation"

	"github.com/spf13/viper"
)

const (
	DefaultStartTimeout = 15 * time.Second
	DefaultStopTimeout  = 10 * time.Second

	// DefaultDevJWTSecret is the development-only signing secret. Production must
	// override auth.jwt_secret; Config.Validate rejects the default there.
	DefaultDevJWTSecret = "dev-only-insecure-jwt-secret-change-me"

	// DefaultDevCredentialKey is the development-only AES-256-GCM key for
	// reversible provisioning credentials. Production must override
	// marketplace.credential_key; Config.Validate rejects the default there.
	DefaultDevCredentialKey = "dev-only-insecure-credential-key-change-me"
)

type Config struct {
	App       AppConfig       `mapstructure:"app" validate:"required"`
	Server    ServerConfig    `mapstructure:"api" validate:"required"`
	Database  DatabaseConfig  `mapstructure:"database" validate:"required"`
	Logger    LoggerConfig    `mapstructure:"logger" validate:"required"`
	Redis     RedisConfig     `mapstructure:"redis" validate:"required"`
	Rabbit    RabbitConfig    `mapstructure:"rabbitmq" validate:"required"`
	Migration MigrationConfig `mapstructure:"migration" validate:"required"`
	Auth      AuthConfig      `mapstructure:"auth" validate:"required"`
	// Marketplace carries the provider marketplace business knobs, the Tripay
	// gateway keys, and the credential encryption key (wifi-2).
	Marketplace MarketplaceConfig `mapstructure:"marketplace" validate:"required"`
}

type AppConfig struct {
	Name        string       `mapstructure:"name" validate:"required"`
	Environment enum.EnvEnum `mapstructure:"environment" validate:"enum" default:"development" normalize:"trim,lower"`
	Timezone    string       `mapstructure:"timezone" validate:"timezone" default:"UTC"`
}

type ServerConfig struct {
	Host         string        `mapstructure:"host" default:"localhost"`
	Port         int           `mapstructure:"port" validate:"gte=1,lte=65535" default:"8080"`
	GRPCPort     int           `mapstructure:"grpc_port" validate:"gte=1,lte=65535" default:"9090"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout" validate:"gt=0" default:"10s"`
	WriteTimeout time.Duration `mapstructure:"write_timeout" validate:"gt=0" default:"10s"`
	IdleTimeout  time.Duration `mapstructure:"idle_timeout" validate:"gt=0" default:"60s"`
}

type DatabaseConfig struct {
	Driver          DatabaseDriverEnum `mapstructure:"driver" validate:"enum" normalize:"trim,lower"`
	Host            string             `mapstructure:"host" validate:"required"`
	Port            int                `mapstructure:"port" validate:"gte=1,lte=65535" default:"5432"`
	User            string             `mapstructure:"user" validate:"required"`
	Password        string             `mapstructure:"password"`
	DBName          string             `mapstructure:"db_name" validate:"required"`
	SSLMode         string             `mapstructure:"ssl_mode" default:"disable"`
	Timezone        string             `mapstructure:"timezone" validate:"timezone" default:"UTC"`
	MaxOpenConns    int                `mapstructure:"max_open_conns" validate:"gte=0" default:"20"`
	MaxIdleConns    int                `mapstructure:"max_idle_conns" validate:"gte=0,ltefield=MaxOpenConns" default:"5"`
	ConnMaxLifetime time.Duration      `mapstructure:"conn_max_lifetime" validate:"gte=0" default:"1h"`
	ConnMaxIdleTime time.Duration      `mapstructure:"conn_max_idle_time" validate:"gte=0" default:"30m"`
	// Sync runs GORM auto-migration of the owned entities on boot (dev only).
	// Production uses the out-of-band `cmd/migration` Atlas step.
	Sync bool `mapstructure:"sync" default:"true"`
	// Cache enables the GORM query cache plugin (memory-backed by default).
	Cache     bool          `mapstructure:"cache" default:"false"`
	CacheTime time.Duration `mapstructure:"cache_time" validate:"gte=0" default:"5m"`
}

type DatabaseDriverEnum string

const (
	DatabaseDriverPostgres DatabaseDriverEnum = "postgres"
	DatabaseDriverMySQL    DatabaseDriverEnum = "mysql"
)

func (e DatabaseDriverEnum) ToString() string {
	switch e {
	case DatabaseDriverPostgres, DatabaseDriverMySQL:
		return string(e)
	default:
		return ""
	}
}

func (e DatabaseDriverEnum) IsValid() bool {
	switch e {
	case DatabaseDriverPostgres, DatabaseDriverMySQL:
		return true
	default:
		return false
	}
}

type LoggerConfig struct {
	Level      enum.LogLevelEnum  `mapstructure:"level" validate:"enum" default:"info" normalize:"trim,lower"`
	Format     enum.LogFormatEnum `mapstructure:"format" validate:"enum" default:"json" normalize:"trim,lower"`
	OutputPath string             `mapstructure:"output_path" default:"stdout"`
}

type RedisConfig struct {
	Host      string `mapstructure:"host"`
	Port      int    `mapstructure:"port" validate:"gte=1,lte=65535" default:"6379"`
	Password  string `mapstructure:"password"`
	DB        int    `mapstructure:"db" validate:"gte=0" default:"0"`
	KeyPrefix string `mapstructure:"key_prefix" default:"vibe:"`
	PoolSize  int    `mapstructure:"pool_size" validate:"gte=0" default:"10"`
}

type RabbitConfig struct {
	URI           string `mapstructure:"uri"`
	EventExchange string `mapstructure:"event_exchange" default:"vibe.events"`
}

type MigrationConfig struct {
	MigrationsDir string `mapstructure:"migrations_dir" default:"migrations"`
	Debug         bool   `mapstructure:"debug" default:"false"`
}

// AuthConfig holds phone-number authentication knobs: JWT signing, token TTLs,
// OTP lifecycle, login lockout, and SMS delivery selection.
type AuthConfig struct {
	JWTSecret  string        `mapstructure:"jwt_secret" validate:"required,min=16" default:"dev-only-insecure-jwt-secret-change-me"`
	JWTIssuer  string        `mapstructure:"jwt_issuer" validate:"required" default:"wifi-store"`
	AccessTTL  time.Duration `mapstructure:"access_ttl" validate:"gt=0" default:"15m"`
	RefreshTTL time.Duration `mapstructure:"refresh_ttl" validate:"gt=0" default:"720h"`

	OTPLength         int           `mapstructure:"otp_length" validate:"gte=4,lte=8" default:"6"`
	OTPTTL            time.Duration `mapstructure:"otp_ttl" validate:"gt=0" default:"5m"`
	OTPMaxAttempts    int           `mapstructure:"otp_max_attempts" validate:"gte=1" default:"5"`
	OTPResendCooldown time.Duration `mapstructure:"otp_resend_cooldown" validate:"gte=0" default:"60s"`

	LoginMaxAttempts  int           `mapstructure:"login_max_attempts" validate:"gte=1" default:"5"`
	LoginLockDuration time.Duration `mapstructure:"login_lock_duration" validate:"gt=0" default:"15m"`

	// SMSProvider selects the sms.Sender implementation. "log" writes the message
	// to the application log; real providers are registered in infrastructure.
	SMSProvider string `mapstructure:"sms_provider" default:"log"`
	// ExposeDevOTP echoes the generated OTP in the API response. Ignored outside
	// development environments.
	ExposeDevOTP bool `mapstructure:"expose_dev_otp" default:"true"`
}

// MarketplaceConfig holds the provider marketplace knobs: session and top-up
// lifetimes, withdrawal policy, margins, Tripay gateway credentials, and the key
// that encrypts provisioning credentials. The amount defaults are provisional
// and reviewable; changing one changes money behavior (requirements D32).
type MarketplaceConfig struct {
	// CredentialKey derives the AES-256-GCM key used by internal/pkg/secretbox.
	CredentialKey string `mapstructure:"credential_key" validate:"required,min=32" default:"dev-only-insecure-credential-key-change-me"`

	CaptiveSessionTTL time.Duration `mapstructure:"captive_session_ttl" validate:"gt=0" default:"30m"`
	RebindBudget      int           `mapstructure:"rebind_budget" validate:"gte=0" default:"2"`

	TopUpTTL            time.Duration `mapstructure:"topup_ttl" validate:"gt=0" default:"15m"`
	TopUpMinAmount      int64         `mapstructure:"topup_min_amount" validate:"gt=0" default:"5000"`
	TopUpMaxAmount      int64         `mapstructure:"topup_max_amount" validate:"gt=0" default:"2000000"`
	AdjustmentCap       int64         `mapstructure:"adjustment_cap" validate:"gte=0" default:"250000"`
	ProviderHold        time.Duration `mapstructure:"provider_hold" validate:"gt=0" default:"168h"`
	WithdrawalThreshold int64         `mapstructure:"withdrawal_threshold" validate:"gte=0" default:"100000"`

	ProvisioningRetryWindow time.Duration `mapstructure:"provisioning_retry_window" validate:"gt=0" default:"24h"`
	// ProvisioningRetryInterval is how often the retry sweep looks for due
	// dispatches. Requirements D16 bounds the pull pump at 30 seconds.
	ProvisioningRetryInterval time.Duration `mapstructure:"provisioning_retry_interval" validate:"gt=0" default:"30s"`

	MarginMin int64 `mapstructure:"margin_min" validate:"gte=0" default:"0"`
	MarginMax int64 `mapstructure:"margin_max" validate:"gte=0" default:"100000"`

	// StatusPollInterval is the interval the portal page should poll a Captive
	// Session status while provisioning is in flight.
	StatusPollInterval time.Duration `mapstructure:"status_poll_interval" validate:"gt=0" default:"3s"`

	// TripayAPIKey and TripayMerchantCode open a transaction; TripayPrivateKey
	// verifies the X-Callback-Signature HMAC on the raw callback body.
	TripayAPIKey       string `mapstructure:"tripay_api_key"`
	TripayPrivateKey   string `mapstructure:"tripay_private_key"`
	TripayMerchantCode string `mapstructure:"tripay_merchant_code"`
	// TripayBaseURL is the gateway origin; empty falls back to Tripay production.
	TripayBaseURL string `mapstructure:"tripay_base_url" validate:"omitempty,url"`
	// TripayCallbackURL is the callback URL sent with a create request; empty lets
	// Tripay use the merchant dashboard's default callback URL.
	TripayCallbackURL string `mapstructure:"tripay_callback_url" validate:"omitempty,url"`
}

// IsProduction reports whether the process is running in the production env.
func (c *Config) IsProduction() bool {
	return c.App.Environment == enum.PRODUCTION
}

func (c *Config) Validate() error {
	normalizeFromTags(reflect.ValueOf(c).Elem())
	if err := validation.Validate(c); err != nil {
		return err
	}
	if c.IsProduction() && c.Auth.JWTSecret == DefaultDevJWTSecret {
		return errors.New("auth.jwt_secret must not be the development default in production")
	}
	if c.IsProduction() && c.Marketplace.CredentialKey == DefaultDevCredentialKey {
		return errors.New("marketplace.credential_key must not be the development default in production")
	}
	if c.Marketplace.TopUpMaxAmount < c.Marketplace.TopUpMinAmount {
		return errors.New("marketplace.topup_max_amount must be greater than or equal to marketplace.topup_min_amount")
	}
	if c.Marketplace.MarginMax < c.Marketplace.MarginMin {
		return errors.New("marketplace.margin_max must be greater than or equal to marketplace.margin_min")
	}
	return nil
}

func NewConfig() (*Config, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("./config")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaultsFromTags(v, reflect.TypeOf(Config{}), "")
	if err := bindEnvFields(v, reflect.TypeOf(Config{}), ""); err != nil {
		return nil, err
	}

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
	}

	var config Config
	if err := v.Unmarshal(&config); err != nil {
		return nil, err
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &config, nil
}

func bindEnvFields(v *viper.Viper, t reflect.Type, prefix string) error {
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		path := field.Tag.Get("mapstructure")
		if path == "" {
			path = strings.ToLower(field.Name)
		}
		if prefix != "" {
			path = prefix + "." + path
		}

		fieldType := field.Type
		if fieldType.Kind() == reflect.Struct && fieldType != reflect.TypeOf(time.Duration(0)) {
			if err := bindEnvFields(v, fieldType, path); err != nil {
				return err
			}
			continue
		}

		envName := strings.ToUpper(strings.ReplaceAll(path, ".", "_"))
		if err := v.BindEnv(path, envName); err != nil {
			return err
		}
	}
	return nil
}

func normalizeFromTags(v reflect.Value) {
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		structField := v.Type().Field(i)

		if field.Kind() == reflect.Struct && field.Type() != reflect.TypeOf(time.Duration(0)) {
			normalizeFromTags(field)
			continue
		}
		if !field.CanSet() || field.Kind() != reflect.String {
			continue
		}

		value := field.String()
		for _, op := range strings.Split(structField.Tag.Get("normalize"), ",") {
			switch strings.TrimSpace(op) {
			case "trim":
				value = strings.TrimSpace(value)
			case "lower":
				value = strings.ToLower(value)
			}
		}
		field.SetString(value)
	}
}

func setDefaultsFromTags(v *viper.Viper, t reflect.Type, prefix string) {
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		path := field.Tag.Get("mapstructure")
		if path == "" {
			path = strings.ToLower(field.Name)
		}
		if prefix != "" {
			path = prefix + "." + path
		}

		fieldType := field.Type
		if fieldType.Kind() == reflect.Struct && fieldType != reflect.TypeOf(time.Duration(0)) {
			setDefaultsFromTags(v, fieldType, path)
			continue
		}

		if defaultValue, ok := field.Tag.Lookup("default"); ok {
			v.SetDefault(path, defaultValue)
		}
	}
}
