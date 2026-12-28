package entity

import "time"

// Adjustment is one attributed Customer-Service correction of a Wallet balance.
// It is the source aggregate an adjustment LedgerEntry points at, so the entry
// keeps the operator and reason while the unique ledger index can name this row
// as its reference. A correction is not idempotent on its own: API-WALLET-006
// carries no key, and each submitted correction is its own audited row.
type Adjustment struct {
	ID        uint   `json:"id" gorm:"primaryKey"`
	AccountID uint   `json:"account_id" gorm:"not null;index"`
	Amount    int64  `json:"amount" gorm:"not null"`
	Reason    string `json:"reason" gorm:"size:300;not null"`
	ActorID   uint   `json:"actor_id" gorm:"not null"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Adjustment) TableName() string { return "adjustments" }
