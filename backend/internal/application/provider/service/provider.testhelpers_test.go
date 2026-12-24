package service_test

import (
	"testing"
	"time"

	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	providerRepository "vibe-ddd-golang/internal/application/provider/repository"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
	userRepository "vibe-ddd-golang/internal/application/user/repository"
	"vibe-ddd-golang/internal/common/params"
	database "vibe-ddd-golang/internal/pkg/db"
	"vibe-ddd-golang/internal/pkg/testutil"
)

func userRepo(t *testing.T, db *database.Database) userRepository.UserRepository {
	t.Helper()
	return userRepository.NewUserRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
}

func providerRepo(t *testing.T, db *database.Database) providerRepository.ProviderRepository {
	t.Helper()
	return providerRepository.NewProviderRepository(
		params.Params{MainDB: db}, testutil.NewSilentLogger(),
	)
}

func activeAccount() *userEntity.User {
	return &userEntity.User{
		Name:      "Applicant",
		Phone:     "+6281234567890",
		Password:  "hashed",
		Role:      userEntity.UserRoleCustomer,
		Status:    userEntity.UserStatusActive,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
}

func pendingProvider(ownerID uint) *providerEntity.Provider {
	return &providerEntity.Provider{
		Key:               "kopi-net",
		Name:              "Kopi Net",
		LegalName:         "Kopi Net Digital",
		Status:            providerEntity.ProviderStatusPending,
		OwnerUserID:       ownerID,
		BankName:          "BCA",
		BankAccountNumber: "1234567890",
		BankAccountHolder: "Kopi Net Digital",
		ContactPhone:      "081234567890",
		AdapterKind:       providerEntity.AdapterKindPull,
		CreatedAt:         time.Now().UTC(),
		UpdatedAt:         time.Now().UTC(),
	}
}
