package dto

import "time"

// WalletEntry is the customer-facing projection of one ledger entry. It is an
// explicit allow-list: memo, actor, currency, bank, and credential fields are
// deliberately absent (AC-WALLET-014).
type WalletEntry struct {
	ID            uint      `json:"id"`
	Kind          string    `json:"kind"`
	Amount        int64     `json:"amount"`
	ReferenceType string    `json:"reference_type"`
	ReferenceID   uint      `json:"reference_id"`
	CreatedAt     time.Time `json:"created_at"`
}

// WalletResponse is API-WALLET-001. Balance is derived from the same entries the
// response carries, so the two can never disagree; the currency is always IDR.
type WalletResponse struct {
	AccountID uint          `json:"account_id"`
	Balance   int64         `json:"balance"`
	Currency  string        `json:"currency"`
	Entries   []WalletEntry `json:"entries"`
}
