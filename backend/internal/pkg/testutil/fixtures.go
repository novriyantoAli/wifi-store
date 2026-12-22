package testutil

import (
	"time"

	"vibe-ddd-golang/internal/application/payment/dto"
	"vibe-ddd-golang/internal/application/payment/entity"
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
