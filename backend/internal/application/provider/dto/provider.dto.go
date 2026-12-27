package dto

import "time"

// ApplyProviderRequest is API-PROV-001. The bank account holder must equal the
// legal name; the service enforces that cross-field rule because it is the
// identity check an Admin approves.
type ApplyProviderRequest struct {
	Name         string     `json:"name" validate:"required,min=3,max=150"`
	LegalName    string     `json:"legal_name" validate:"required,min=3,max=150"`
	Bank         BankDetail `json:"bank" validate:"required"`
	Adapter      Adapter    `json:"adapter" validate:"required"`
	ContactPhone string     `json:"contact_phone" validate:"required,min=8,max=20"`
}

type BankDetail struct {
	BankName      string `json:"bank_name" validate:"required,min=2,max=100"`
	AccountNumber string `json:"account_number" validate:"required,min=4,max=34"`
	AccountHolder string `json:"account_holder" validate:"required,min=3,max=150"`
}

type Adapter struct {
	Kind     string `json:"kind" validate:"required,oneof=pull grpc"`
	Endpoint string `json:"endpoint" validate:"omitempty,max=255"`
}

// ProviderApplyResponse is the 201 payload. Provisioning.Token is returned
// exactly once for a pull Provider; only its hash is stored.
type ProviderApplyResponse struct {
	ID           uint                    `json:"id"`
	Name         string                  `json:"name"`
	Status       string                  `json:"status"`
	CreatedAt    time.Time               `json:"created_at"`
	Provisioning *ProvisioningTokenGrant `json:"provisioning,omitempty"`
}

type ProvisioningTokenGrant struct {
	Token string `json:"token"`
}

// ProviderResponse is API-PROV-002. It deliberately exposes the adapter kind
// only: no endpoint token, certificate fingerprint, bank account, or margin.
type ProviderResponse struct {
	ID               uint           `json:"id"`
	Name             string         `json:"name"`
	Status           string         `json:"status"`
	RejectionReason  *string        `json:"rejection_reason"`
	SalesSuspended   bool           `json:"sales_suspended"`
	SettlementFrozen bool           `json:"settlement_frozen"`
	Adapter          AdapterSummary `json:"adapter"`
}

type AdapterSummary struct {
	Kind string `json:"kind"`
}

// DecisionRequest is API-PROV-003. Reason is required when rejecting and
// CertificateFingerprint is required for a gRPC Provider approval.
type DecisionRequest struct {
	Decision               string  `json:"decision" validate:"required,oneof=approve reject"`
	Reason                 *string `json:"reason" validate:"omitempty,min=5,max=500"`
	CertificateFingerprint *string `json:"certificate_fingerprint" validate:"omitempty,max=128"`
}

type ProviderDecisionResponse struct {
	ID              uint    `json:"id"`
	Status          string  `json:"status"`
	RejectionReason *string `json:"rejection_reason,omitempty"`
}

// SetSwitchesRequest is API-PROV-004. Both flags are required so an omitted one
// cannot silently keep its old value; the two switches stay independent.
type SetSwitchesRequest struct {
	SalesSuspended   *bool `json:"sales_suspended" validate:"required"`
	SettlementFrozen *bool `json:"settlement_frozen" validate:"required"`
}

type ProviderSwitchesResponse struct {
	ID               uint `json:"id"`
	SalesSuspended   bool `json:"sales_suspended"`
	SettlementFrozen bool `json:"settlement_frozen"`
}

// ProvisioningConfig is the adapter configuration the provisioning domain needs
// to dispatch a credential. It intentionally ignores both switches: an Order
// accepted before sales were suspended must still be provisioned (AC-PROV-008),
// and a frozen settlement never blocks delivery.
type ProvisioningConfig struct {
	ProviderID             uint
	ProviderKey            string
	Status                 string
	SalesSuspended         bool
	AdapterKind            string
	AdapterEndpoint        string
	CertificateFingerprint *string
	ProvisioningTokenHash  *string
	Margin                 int64
}

// ProviderProfileResponse is API-PROV-005. The Provider is resolved from the
// caller's membership, so the profile is always the caller's own: no bank
// account, adapter endpoint, provisioning token, or margin appears here.
type ProviderProfileResponse struct {
	ID               uint            `json:"id"`
	Name             string          `json:"name"`
	Status           string          `json:"status"`
	SalesSuspended   bool            `json:"sales_suspended"`
	SettlementFrozen bool            `json:"settlement_frozen"`
	Balance          ProviderBalance `json:"balance"`
}

// ProviderBalance is derived from settlement entries, never stored (ADR 0004).
// The totals are filled by the settlement domain; until it exists the zero value
// is returned and the deviation is recorded on T-002.
type ProviderBalance struct {
	Available int64  `json:"available"`
	Pending   int64  `json:"pending"`
	Held      int64  `json:"held"`
	Claimed   int64  `json:"claimed"`
	Currency  string `json:"currency"`
}
