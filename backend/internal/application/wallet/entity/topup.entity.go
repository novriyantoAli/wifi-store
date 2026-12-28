package entity

import "time"

// TopUpStatus is the closed lifecycle of a gateway Top-Up: it is created pending,
// becomes paid only through a verified callback that credits the Wallet once, and
// an unpaid Top-Up is expired once its lifetime passes.
type TopUpStatus string

const (
	TopUpStatusPending TopUpStatus = "pending"
	TopUpStatusPaid    TopUpStatus = "paid"
	TopUpStatusExpired TopUpStatus = "expired"
)

func (s TopUpStatus) String() string { return string(s) }

// TopUp is one gateway payment request for a Wallet credit. It stores the QR
// payload the page renders locally and the lifetime that bounds the unpaid state;
// no Wallet entry exists until a verified callback marks it paid, in the same
// transaction that appends the credit (REQ-WALLET-002).
//
// The unique (account_id, idempotency_key) index makes one Top-Up row per key;
// reference is unique because it is both the API identity and Tripay's
// merchant_ref; gateway_reference is unique because one paid gateway transaction
// may never credit two Top-Ups (AC-WALLET-008).
type TopUp struct {
	ID        uint   `json:"id" gorm:"primaryKey"`
	Reference string `json:"reference" gorm:"size:100;not null;uniqueIndex"`
	AccountID uint   `json:"account_id" gorm:"not null;uniqueIndex:idx_topups_account_idempotency,priority:1"`
	// IdempotencyKey is the trimmed Idempotency-Key for gateway top-ups, and the
	// evidence_ref for a manual one, so both paths hold one row per key.
	IdempotencyKey string      `json:"idempotency_key" gorm:"size:128;not null;uniqueIndex:idx_topups_account_idempotency,priority:2"`
	Amount         int64       `json:"amount" gorm:"not null"`
	Status         TopUpStatus `json:"status" gorm:"size:20;not null;default:pending"`
	QRString       string      `json:"qr_string" gorm:"type:text;not null;default:''"`
	ExpiresAt      time.Time   `json:"expires_at" gorm:"not null"`
	PaidAt         *time.Time  `json:"paid_at,omitempty"`

	// GatewayReference is Tripay's own transaction reference. A manual Top-Up has
	// none. Unique nullable, so a replayed callback cannot credit a second row.
	GatewayReference *string `json:"gateway_reference,omitempty" gorm:"size:128;uniqueIndex"`
	// RawPayload keeps the callback body for dispute resolution, minus card data.
	RawPayload *string `json:"raw_payload,omitempty" gorm:"type:jsonb"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (TopUp) TableName() string { return "topups" }

// EffectiveStatus derives the expired state from the lifetime, so a read reports
// an unpaid Top-Up past expires_at as expired without a background sweep.
func (t *TopUp) EffectiveStatus(now time.Time) TopUpStatus {
	if t.Status == TopUpStatusPending && !now.Before(t.ExpiresAt) {
		return TopUpStatusExpired
	}
	return t.Status
}
