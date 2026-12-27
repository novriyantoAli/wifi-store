package dto

import "time"

// BalanceEntry is one earning or reversal on a Provider's ledger, projected for
// `API-SETTLE-001`. Only base prices appear: the margin between base and final
// price never becomes Provider money (AC-SETTLE-001). OrderID is the ledger
// reference the money points at.
type BalanceEntry struct {
	ID          uint       `json:"id"`
	Kind        string     `json:"kind"`
	Amount      int64      `json:"amount"`
	OrderID     uint       `json:"order_id"`
	AvailableAt *time.Time `json:"available_at,omitempty"`
}

// ProviderBalanceResponse is `API-SETTLE-001`. The four totals are derived from
// ledger entries and Orders on every read; none of them is stored (ADR 0004).
type ProviderBalanceResponse struct {
	Available int64          `json:"available"`
	Pending   int64          `json:"pending"`
	Held      int64          `json:"held"`
	Claimed   int64          `json:"claimed"`
	Currency  string         `json:"currency"`
	Entries   []BalanceEntry `json:"entries"`
}

// WithdrawRequest is `API-SETTLE-002`'s body. The idempotency key travels in the
// header; the service owns the threshold and available checks, because both depend
// on the ledger rather than on the shape of the body.
type WithdrawRequest struct {
	Amount int64 `json:"amount" validate:"required,gt=0"`
}

// WithdrawalResponse is `API-SETTLE-002`'s success body.
type WithdrawalResponse struct {
	ID          uint      `json:"id"`
	ProviderID  uint      `json:"provider_id"`
	Amount      int64     `json:"amount"`
	Status      string    `json:"status"`
	RequestedAt time.Time `json:"requested_at"`
}

// WithdrawalItem is one row of `API-SETTLE-003`.
type WithdrawalItem struct {
	ID          uint       `json:"id"`
	Amount      int64      `json:"amount"`
	Status      string     `json:"status"`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	DecidedBy   *uint      `json:"decided_by,omitempty"`
}

// WithdrawalListResponse is `API-SETTLE-003`.
type WithdrawalListResponse struct {
	Items []WithdrawalItem `json:"items"`
}

// WithdrawalDecisionRequest is `API-SETTLE-004`'s body. Reason is required for a rejection
// and is recorded only in the decision log; the withdrawal row carries the actor
// and the instant.
type WithdrawalDecisionRequest struct {
	Decision string `json:"decision" validate:"required,oneof=approve reject"`
	// The 5–300 bound is the service's, because a rejection needs it and an
	// approval does not; a tag here would give the same rule a second message.
	Reason string `json:"reason"`
}

// DecisionResponse is `API-SETTLE-004`'s success body.
type DecisionResponse struct {
	ID        uint      `json:"id"`
	Status    string    `json:"status"`
	DecidedBy uint      `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
}
