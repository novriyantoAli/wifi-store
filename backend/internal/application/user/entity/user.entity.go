package entity

import (
	"time"

	"gorm.io/gorm"
)

// User is the account aggregate. The canonical identity is the E.164 phone
// number issued by the auth domain; email is optional profile data.
type User struct {
	ID       uint       `json:"id" gorm:"primaryKey"`
	Name     string     `json:"name" gorm:"size:150;not null"`
	Phone    string     `json:"phone" gorm:"size:20;uniqueIndex;not null"`
	Email    *string    `json:"email" gorm:"size:255;uniqueIndex"`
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
)

func (r UserRole) String() string { return string(r) }

func (r UserRole) IsValid() bool {
	switch r {
	case UserRoleCustomer, UserRoleAdmin:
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
