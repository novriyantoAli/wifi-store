package entity

import "time"

// RefreshToken is a revocable session credential. Only the SHA-256 hash of the
// opaque token is stored, so a database leak cannot be replayed against the API.
type RefreshToken struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	UserID    uint      `json:"user_id" gorm:"index;not null"`
	TokenHash string    `json:"-" gorm:"size:64;uniqueIndex;not null"`
	ExpiresAt time.Time `json:"expires_at" gorm:"not null"`

	RevokedAt      *time.Time `json:"revoked_at"`
	ReplacedByHash *string    `json:"replaced_by_hash" gorm:"size:64"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (RefreshToken) TableName() string {
	return "refresh_tokens"
}
