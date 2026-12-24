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

// WalletResponse is API-WALLET-001. Balance is derived from entries; the
// currency is always IDR.
type WalletResponse struct {
	AccountID uint          `json:"account_id"`
	Balance   int64         `json:"balance"`
	Currency  string        `json:"currency"`
	Entries   []WalletEntry `json:"entries"`
}

// DebitRequest is the checkout seam T-007 uses inside its own transaction.
// Amount is the positive amount to remove; the ledger stores it negated.
type DebitRequest struct {
	AccountID     uint
	Amount        int64
	ReferenceType string
	ReferenceID   uint
}

// DebitResponse reports the movement and the balance after it, so a caller can
// show the post-checkout Wallet without a second read.
type DebitResponse struct {
	AccountID uint        `json:"account_id"`
	Amount    int64       `json:"amount"`
	Balance   int64       `json:"balance"`
	Entry     WalletEntry `json:"entry"`
}
