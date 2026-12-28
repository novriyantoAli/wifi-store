package entity

import "time"

// WithdrawalStatus is the closed lifecycle of a Withdrawal: a Provider asks,
// and only an Admin moves it out of requested.
type WithdrawalStatus string

const (
	WithdrawalStatusRequested WithdrawalStatus = "requested"
	WithdrawalStatusApproved  WithdrawalStatus = "approved"
	WithdrawalStatusRejected  WithdrawalStatus = "rejected"
)

func (s WithdrawalStatus) String() string { return string(s) }

// Withdrawal is one request to move a Provider's available earnings to its bank
// account. It stores the reservation, not a balance: the amount is the sum of the
// earnings its claims point at, so the ledger stays the only source of money
// (ADR 0004). The unique (provider_id, idempotency_key) index is what makes a
// repeated request return the stored one instead of reserving twice.
type Withdrawal struct {
	ID          uint             `json:"id" gorm:"primaryKey"`
	ProviderID  uint             `json:"provider_id" gorm:"not null;index;uniqueIndex:idx_withdrawals_provider_idempotency,priority:1"`
	Amount      int64            `json:"amount" gorm:"not null"`
	Status      WithdrawalStatus `json:"status" gorm:"size:20;not null;default:requested"`
	RequestedBy uint             `json:"requested_by" gorm:"not null"`

	// DecidedBy and DecidedAt are set once, by the Admin decision, so the actor
	// behind an approval or rejection is recorded on the row (AC-SETTLE-009).
	DecidedBy *uint      `json:"decided_by,omitempty"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`

	IdempotencyKey string `json:"idempotency_key" gorm:"size:128;not null;uniqueIndex:idx_withdrawals_provider_idempotency,priority:2"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Withdrawal) TableName() string { return "withdrawals" }

// WithdrawalClaim reserves one ledger entry for one Withdrawal. LedgerEntryID is
// unique alone: an earning is claimed by at most one withdrawal, which is what
// makes two simultaneous requests unable to reserve the same money (ADR 0004,
// AC-SETTLE-010). Rejecting a withdrawal deletes its claims, returning the
// earnings to available.
type WithdrawalClaim struct {
	ID            uint `json:"id" gorm:"primaryKey"`
	WithdrawalID  uint `json:"withdrawal_id" gorm:"not null;index"`
	LedgerEntryID uint `json:"ledger_entry_id" gorm:"not null;uniqueIndex"`

	// CreatedAt records when the reservation was made; a claim is never edited,
	// so it carries no updated_at (provider_members has the same shape).
	CreatedAt time.Time `json:"created_at"`
}

func (WithdrawalClaim) TableName() string { return "withdrawal_claims" }
