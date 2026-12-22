package entity

import "time"

// OTPPurpose scopes a challenge to one flow so a code minted for registration
// cannot be replayed elsewhere.
type OTPPurpose string

const (
	OTPPurposeRegister OTPPurpose = "register"
)

func (p OTPPurpose) String() string { return string(p) }

func (p OTPPurpose) IsValid() bool {
	switch p {
	case OTPPurposeRegister:
		return true
	default:
		return false
	}
}

// OTPChallenge is one issued one-time code. Only the hash is stored; the code
// itself is delivered over SMS and never persisted.
type OTPChallenge struct {
	ID       uint       `json:"id" gorm:"primaryKey"`
	Phone    string     `json:"phone" gorm:"size:20;index;not null"`
	Purpose  OTPPurpose `json:"purpose" gorm:"size:20;not null"`
	CodeHash string     `json:"-" gorm:"size:64;not null"`
	Attempts int        `json:"attempts" gorm:"not null;default:0"`

	ExpiresAt  time.Time  `json:"expires_at" gorm:"not null"`
	ConsumedAt *time.Time `json:"consumed_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (OTPChallenge) TableName() string {
	return "otp_challenges"
}
