package testutil

import (
	"time"

	"vibe-ddd-golang/internal/application/payment/dto"
	"vibe-ddd-golang/internal/application/payment/entity"
	providerEntity "vibe-ddd-golang/internal/application/provider/entity"
	userDto "vibe-ddd-golang/internal/application/user/dto"
	userEntity "vibe-ddd-golang/internal/application/user/entity"
)

// User fixtures
func CreateUserFixture() *userEntity.User {
	email := "john@example.com"
	return &userEntity.User{
		ID:        1,
		Name:      "John Doe",
		Phone:     "+628123456789",
		Email:     &email,
		Password:  "$2a$10$example.hashed.password",
		Role:      userEntity.UserRoleCustomer,
		Status:    userEntity.UserStatusActive,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func CreateUpdateUserRequestFixture() *userDto.UpdateUserRequest {
	email := "john.updated@example.com"
	return &userDto.UpdateUserRequest{
		Name:  "John Updated",
		Email: &email,
	}
}

// Payment fixtures
func CreatePaymentFixture() *entity.Payment {
	return &entity.Payment{
		ID:          1,
		Amount:      100.50,
		Currency:    "USD",
		Status:      entity.PaymentStatusPending,
		Description: "Test payment",
		UserID:      1,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

func CreatePaymentRequestFixture() *dto.CreatePaymentRequest {
	return &dto.CreatePaymentRequest{
		Amount:      100.50,
		Currency:    "USD",
		Description: "Test payment",
		UserID:      1,
	}
}

func CreateUpdatePaymentRequestFixture() *dto.UpdatePaymentRequest {
	return &dto.UpdatePaymentRequest{
		Status:      entity.PaymentStatusCompleted.String(),
		Description: "Payment completed",
	}
}

func CreatePaymentFilterFixture() *dto.PaymentFilter {
	return &dto.PaymentFilter{
		Status:   "pending",
		Currency: "USD",
		UserID:   1,
		Page:     1,
		PageSize: 10,
	}
}

// CreateProviderFixture builds a pending Provider with the bank, contact, and
// adapter values the specs treat as private. Every package that seeds a Provider
// goes through it, so a new required column is added in one place instead of three
// near-identical literals drifting apart. Timestamps are left zero so GORM stamps
// them: a fixture that pinned time.Now() would make two seeds compete on ordering
// and the caller could not choose a time it wants to assert.
func CreateProviderFixture(key, name string, ownerID uint) *providerEntity.Provider {
	return &providerEntity.Provider{
		Key:               key,
		Name:              name,
		LegalName:         name + " Digital",
		Status:            providerEntity.ProviderStatusPending,
		OwnerUserID:       ownerID,
		BankName:          "BCA",
		BankAccountNumber: "1234567890",
		BankAccountHolder: name + " Digital",
		ContactPhone:      "081234567890",
		AdapterKind:       providerEntity.AdapterKindPull,
	}
}
