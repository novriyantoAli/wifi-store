package entity

import (
	"time"

	"gorm.io/gorm"
)

// User is the account aggregate. The canonical identity is the E.164 phone
// number issued by the auth domain; email is optional profile data. Phone is
// unique only among live accounts: its index is partial on `deleted_at IS NULL`,
// so a soft-deleted account keeps its history while the number becomes available
// for registration again. Email stays unique across every row, soft-deleted or
// not.
type User struct {
	ID       uint       `json:"id" gorm:"primaryKey"`
	Name     string     `json:"name" gorm:"size:150;not null"`
	Phone    string     `json:"phone" gorm:"size:20;not null;uniqueIndex:idx_users_phone,where:deleted_at IS NULL"`
	Email    *string    `json:"email" gorm:"size:255;uniqueIndex:idx_users_email"`
	Password string     `json:"-" gorm:"not null"`
	Role     UserRole   `json:"role" gorm:"size:20;not null;default:customer"`
	Status   UserStatus `json:"status" gorm:"size:20;not null;default:pending"`

	FailedLoginAttempts int        `json:"-" gorm:"not null;default:0"`
	LockedUntil         *time.Time `json:"-"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

// UserRole is the authorisation level carried in the access token.
type UserRole string

const (
	UserRoleCustomer UserRole = "customer"
	UserRoleAdmin    UserRole = "admin"
	// UserRoleProvider is bound to exactly one Provider through provider_members;
	// the Role alone never authorizes access to another Provider (ADR 0006).
	UserRoleProvider UserRole = "provider"
	// UserRoleCustomerService may read Orders and Wallets, refund and adjust up to
	// the configured cap, and record manual top-ups. It may not approve Providers,
	// set margins, or decide settlements (ADR 0006).
	UserRoleCustomerService UserRole = "customer_service"
)

func (r UserRole) String() string { return string(r) }

func (r UserRole) IsValid() bool {
	switch r {
	case UserRoleCustomer, UserRoleAdmin, UserRoleProvider, UserRoleCustomerService:
		return true
	default:
		return false
	}
}

// UserStatus is the account lifecycle state. Registration starts at pending and
// only becomes active once the phone number is verified.
type UserStatus string

const (
	UserStatusPending   UserStatus = "pending"
	UserStatusActive    UserStatus = "active"
	UserStatusSuspended UserStatus = "suspended"
)

func (s UserStatus) String() string { return string(s) }

func (s UserStatus) IsValid() bool {
	switch s {
	case UserStatusPending, UserStatusActive, UserStatusSuspended:
		return true
	default:
		return false
	}
}

func (u User) TableName() string {
	return "users"
}
