package entity

import "time"

// ProviderStatus is the approval lifecycle owned by an Admin. It is separate
// from the two operational switches: approval is a fact about identity, while
// sales_suspended and settlement_frozen are decisions that can change at any
// time without altering the status.
type ProviderStatus string

const (
	ProviderStatusPending  ProviderStatus = "pending"
	ProviderStatusApproved ProviderStatus = "approved"
	ProviderStatusRejected ProviderStatus = "rejected"
)

func (s ProviderStatus) String() string { return string(s) }

func (s ProviderStatus) IsValid() bool {
	switch s {
	case ProviderStatusPending, ProviderStatusApproved, ProviderStatusRejected:
		return true
	default:
		return false
	}
}

// AdapterKind selects how a Provider receives hotspot credentials (ADR 0005).
// Pull Providers fetch a script; gRPC Providers accept a synchronous call over a
// registered client certificate.
type AdapterKind string

const (
	AdapterKindPull AdapterKind = "pull"
	AdapterKindGRPC AdapterKind = "grpc"
)

func (k AdapterKind) String() string { return string(k) }

func (k AdapterKind) IsValid() bool {
	switch k {
	case AdapterKindPull, AdapterKindGRPC:
		return true
	default:
		return false
	}
}

// Provider is the marketplace aggregate: a hotspot operator's identity, bank
// account, adapter configuration, default margin, and the two independent
// switches. Its people are ordinary Accounts linked through ProviderMember; the
// token carries a Role, never a Provider id (ADR 0006).
type Provider struct {
	ID uint `json:"id" gorm:"primaryKey"`
	// Key is the Storefront path segment. The column is wider than the window in
	// key.go so tightening the window never needs a migration.
	Key       string         `json:"key" gorm:"size:80;not null;uniqueIndex:idx_providers_key"`
	Name      string         `json:"name" gorm:"size:150;not null;uniqueIndex:idx_providers_name_active,where:status <> 'rejected'"`
	LegalName string         `json:"legal_name" gorm:"size:150;not null"`
	Status    ProviderStatus `json:"status" gorm:"size:20;not null;default:pending"`

	// OwnerUserID is the Account that applied. A second non-rejected Provider for
	// the same Account is rejected by both the service and this partial unique
	// index, so concurrent applications cannot both win.
	OwnerUserID uint `json:"owner_user_id" gorm:"not null;uniqueIndex:idx_providers_owner_active,where:status <> 'rejected'"`

	BankName          string `json:"bank_name" gorm:"size:100;not null"`
	BankAccountNumber string `json:"bank_account_number" gorm:"size:34;not null"`
	BankAccountHolder string `json:"bank_account_holder" gorm:"size:150;not null"`

	ContactPhone string `json:"contact_phone" gorm:"size:20;not null"`

	AdapterKind AdapterKind `json:"adapter_kind" gorm:"size:20;not null"`
	// AdapterEndpoint is the Provider's https gRPC endpoint; empty for pull.
	AdapterEndpoint string `json:"adapter_endpoint,omitempty"`
	// AdapterCertificateFingerprint is recorded by the Admin at approval for a
	// gRPC Provider. It is never returned to clients.
	AdapterCertificateFingerprint *string `json:"-" gorm:"size:128"`
	// ProvisioningTokenHash is the SHA-256 of the pull token. Only the hash is
	// stored; the plaintext is returned once at application time.
	ProvisioningTokenHash *string `json:"-" gorm:"size:64;uniqueIndex:idx_providers_provisioning_token_hash"`

	// Margin is the Provider's default dealer margin in IDR. Products may override
	// it; Orders snapshot whichever value applied (REQ-CATALOG-002).
	Margin int64 `json:"margin" gorm:"not null;default:0"`

	SalesSuspended   bool `json:"sales_suspended" gorm:"not null;default:false"`
	SettlementFrozen bool `json:"settlement_frozen" gorm:"not null;default:false"`

	RejectionReason *string    `json:"rejection_reason,omitempty" gorm:"size:500"`
	DecidedBy       *uint      `json:"decided_by,omitempty"`
	DecidedAt       *time.Time `json:"decided_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Provider) TableName() string { return "providers" }

// Withdrawable reports whether the Provider may take money out: approved, and
// its settlement switch not frozen (AC-PROV-006, AC-PROV-009). It is a predicate
// on the aggregate so the withdrawal gate and the provider service cannot
// disagree about it.
func (p *Provider) Withdrawable() bool {
	return p.Status == ProviderStatusApproved && !p.SettlementFrozen
}

// ProviderMember binds one Account to one Provider. user_id is unique on its own:
// one person operates one Provider, so a token's Role can always resolve to
// exactly one membership (ADR 0006).
type ProviderMember struct {
	ID         uint `json:"id" gorm:"primaryKey"`
	ProviderID uint `json:"provider_id" gorm:"not null;index;uniqueIndex:idx_member_provider_user,priority:1"`
	UserID     uint `json:"user_id" gorm:"not null;uniqueIndex:idx_member_provider_user,priority:2;uniqueIndex:idx_member_user_id"`

	CreatedAt time.Time `json:"created_at"`
}

func (ProviderMember) TableName() string { return "provider_members" }
