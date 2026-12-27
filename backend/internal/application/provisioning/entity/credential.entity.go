package entity

import "time"

// Credential is the one hotspot login an Order is fulfilled by. It is written at
// checkout, before any dispatch, and every retry re-sends this same pair: the
// username is globally unique and OrderID is unique, so a Provider upserts by
// username and duplicate delivery cannot create a second router user (ADR 0005,
// AC-ORDER-009).
//
// The password is stored reversibly, because a retry must be able to send it
// again; it is sealed with internal/pkg/secretbox under associated data bound to
// the Order id, so a copied ciphertext cannot be replayed onto another Order.
type Credential struct {
	ID      uint `json:"id" gorm:"primaryKey"`
	OrderID uint `json:"order_id" gorm:"not null;uniqueIndex:idx_credentials_order_id"`
	// ProviderID is denormalized so a pull script is built from one table and the
	// Provider a credential belongs to cannot change after it is issued.
	ProviderID uint `json:"provider_id" gorm:"not null;index:idx_credentials_provider_id"`
	// Username is the router login name; like the Order id it is generated once
	// and never rewritten.
	Username string `json:"username" gorm:"size:64;not null;uniqueIndex:idx_credentials_username"`
	// PasswordCiphertext is the secretbox seal of the generated password.
	PasswordCiphertext string `json:"-" gorm:"size:512;not null"`
	// ProfileRef is the router profile the Product declared at checkout. It is
	// snapshotted because a later Product edit must not silently change which
	// profile an already-paid credential is provisioned into.
	ProfileRef string `json:"profile_ref" gorm:"size:64;not null"`
	// BoundMAC is the Captive Session's device address. One row, one binding: a
	// re-bind overwrites it, so the previous address stops being served
	// (AC-ORDER-016).
	BoundMAC string `json:"bound_mac" gorm:"size:17;not null"`

	// AcknowledgedAt is when the Provider answered for this credential — applied or
	// rejected. A Provider answer is final, so both are claimed with one
	// conditional update and a repeat is reported as already acknowledged.
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`
	// ClosedAt retires a credential the service will never serve again because its
	// Order was canceled before the Provider answered. It is distinct from
	// AcknowledgedAt: a closed credential has no Provider answer, so acknowledging
	// it is the contract's 409, not a repeat.
	ClosedAt *time.Time `json:"closed_at,omitempty"`
	// ExhaustedAt records that the retry window ran out and the Order was handed
	// to support. The credential stays open: a late acknowledgement can still move
	// the Order to active (diagram 0002).
	ExhaustedAt *time.Time `json:"exhausted_at,omitempty"`

	// Attempts counts dispatches, and LastError is the last adapter failure;
	// NextAttemptAt is nil when no retry is scheduled.
	Attempts      int        `json:"attempts" gorm:"not null;default:0"`
	LastError     string     `json:"last_error" gorm:"size:500"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Credential) TableName() string { return "credentials" }

// IsOpen reports whether the credential may still be served in a pull document.
// An acknowledged or closed credential is never sent again; an exhausted one is,
// because a late router fetch is exactly how a manual-review Order recovers.
func (c *Credential) IsOpen() bool {
	return c.AcknowledgedAt == nil && c.ClosedAt == nil
}

// IsTerminal reports whether the credential can no longer be dispatched.
func (c *Credential) IsTerminal() bool {
	return c.AcknowledgedAt != nil || c.ClosedAt != nil
}

// HasProviderAnswer reports whether the Provider already answered, which is what
// makes a repeated acknowledgement a no-op (API-PROV-007's idempotency note).
func (c *Credential) HasProviderAnswer() bool {
	return c.AcknowledgedAt != nil
}
