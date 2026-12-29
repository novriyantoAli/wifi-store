package dto

import "time"

// TopUpRequest is API-WALLET-002's body. The required tag publishes the
// contract's required field to Swagger; the configured bounds live in the service
// so a caller that skips HTTP cannot open an out-of-range Top-Up.
type TopUpRequest struct {
	Amount int64 `json:"amount" validate:"required"`
}

// TopUpResponse is API-WALLET-002's success body: the reference the page polls,
// the amount, and the payload the page renders as a QR image locally. No redirect
// URL is returned (AC-WALLET-005).
type TopUpResponse struct {
	Reference string    `json:"reference"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	QRString  string    `json:"qr_string"`
	ExpiresAt time.Time `json:"expires_at"`
	Status    string    `json:"status"`
}

// TopUpReadResponse is API-WALLET-003's success body. Status is pending, paid,
// or expired; paid_at is null until the gateway callback credits the Wallet.
type TopUpReadResponse struct {
	Reference string     `json:"reference"`
	Amount    int64      `json:"amount"`
	Status    string     `json:"status"`
	ExpiresAt time.Time  `json:"expires_at"`
	PaidAt    *time.Time `json:"paid_at"`
}

// CallbackResponse is API-WALLET-004's success body. Credited is true only when
// this call wrote the Wallet credit; a replay answers false and writes nothing.
type CallbackResponse struct {
	Credited bool `json:"credited"`
}

// ManualTopUpRequest is API-WALLET-005's body. evidence_ref is the idempotency
// key: one credit per evidence_ref, unique across all manual Top-Ups. The tags
// publish the required fields to Swagger; the service owns the trimmed bounds
// because a direct caller skips HTTP.
type ManualTopUpRequest struct {
	AccountID   uint   `json:"account_id" validate:"required"`
	Amount      int64  `json:"amount" validate:"required,gt=0"`
	EvidenceRef string `json:"evidence_ref" validate:"required"`
	Note        string `json:"note"`
}

// AdjustmentRequest is API-WALLET-006's body. A positive amount credits, a
// negative amount debits. The required tags publish the required fields to
// Swagger; the service owns the non-zero rule and the shared trimmed reason window.
type AdjustmentRequest struct {
	Amount int64  `json:"amount" validate:"required"`
	Reason string `json:"reason" validate:"required"`
}

// AdjustmentResponse is the shared success body of API-WALLET-005 and
// API-WALLET-006. It names only the entry, the Account, the amount, and the
// resulting balance: the operator and reason stay on the ledger row (AC-WALLET-014).
type AdjustmentResponse struct {
	EntryID   uint  `json:"entry_id"`
	AccountID uint  `json:"account_id"`
	Amount    int64 `json:"amount"`
	Balance   int64 `json:"balance"`
}
