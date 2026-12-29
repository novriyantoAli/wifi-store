package migration

import (
	authEntity "vibe-ddd-golang/internal/application/auth/entity"
	catalogEntity "vibe-ddd-golang/internal/application/catalog/entity"
	orderEntity "vibe-ddd-golang/internal/application/order/entity"
	paymentEntity "vibe-ddd-golang/internal/application/payment/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	provisioningEntity "vibe-ddd-golang/internal/application/provisioning/entity"
	settlementEntity "vibe-ddd-golang/internal/application/settlement/entity"
	storeEntity "vibe-ddd-golang/internal/application/store/entity"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	database "vibe-ddd-golang/internal/pkg/db"

	"ariga.io/atlas-provider-gorm/gormschema"
)

// entities is the single source of truth for the GORM models this service owns. Atlas
// migrations remain authoritative; this list drives dev DB_SYNC auto-migrate and
// `make migrate-diff`.
func entities() []any {
	return []any{
		userEntity.User{},
		paymentEntity.Payment{},
		authEntity.RefreshToken{},
		authEntity.OTPChallenge{},
		providerEntity.Provider{},
		providerEntity.ProviderMember{},
		catalogEntity.Product{},
		walletEntity.LedgerEntry{},
		walletEntity.TopUp{},
		walletEntity.Adjustment{},
		storeEntity.CaptiveSession{},
		orderEntity.Order{},
		orderEntity.OrderEvent{},
		provisioningEntity.Credential{},
		settlementEntity.Withdrawal{},
		settlementEntity.WithdrawalClaim{},
	}
}

func MigrationEntity(db *database.Database) error {
	return db.Migrate(entities()...)
}

func ListTableEntity() []string {
	return []string{
		userEntity.User{}.TableName(),
		paymentEntity.Payment{}.TableName(),
		authEntity.RefreshToken{}.TableName(),
		authEntity.OTPChallenge{}.TableName(),
		providerEntity.Provider{}.TableName(),
		providerEntity.ProviderMember{}.TableName(),
		catalogEntity.Product{}.TableName(),
		walletEntity.LedgerEntry{}.TableName(),
		walletEntity.TopUp{}.TableName(),
		walletEntity.Adjustment{}.TableName(),
		storeEntity.CaptiveSession{}.TableName(),
		orderEntity.Order{}.TableName(),
		orderEntity.OrderEvent{}.TableName(),
		provisioningEntity.Credential{}.TableName(),
		settlementEntity.Withdrawal{}.TableName(),
		settlementEntity.WithdrawalClaim{}.TableName(),
	}
}

func MigrationServer(driver database.DriverEnum) (*string, error) {
	stmts, err := gormschema.New(driver.ToString()).Load(entities()...)

	return &stmts, err
}
