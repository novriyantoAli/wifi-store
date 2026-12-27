package dto

import "encoding/json"

// Specification is one declared limit in a request body. Its bounds match the
// contract: 1–40 characters for the label and 1–60 for the value.
type Specification struct {
	Label string `json:"label" validate:"required,min=1,max=40"`
	Value string `json:"value" validate:"required,min=1,max=60"`
}

// CreateProductRequest is API-CATALOG-001. A Product is never an open field: the
// Provider must declare the specifications and the router profile before it can
// be published.
type CreateProductRequest struct {
	Name           string          `json:"name" validate:"required,min=3,max=120"`
	Specifications []Specification `json:"specifications" validate:"required,min=1,max=10,dive"`
	ProfileRef     string          `json:"profile_ref" validate:"required,min=1,max=64"`
	BasePrice      int64           `json:"base_price" validate:"required,gt=0,lte=10000000"`
	// Margin is Admin-owned (API-CATALOG-004) and has no meaning on this route. It is
	// declared only so the decoder surfaces it: the handler refuses a body that
	// carries one with 403 (AC-CATALOG-010), so one field has one answer across both
	// Product writes. It is not part of the published body schema.
	Margin json.RawMessage `json:"margin" swaggerignore:"true"`
}

// UpdateProductRequest is API-CATALOG-002. Every field is optional so a PATCH is
// a partial update; status may only move to `published` or `archived`.
type UpdateProductRequest struct {
	Name           *string          `json:"name" validate:"omitempty,min=3,max=120"`
	Specifications *[]Specification `json:"specifications" validate:"omitempty,max=10,dive"`
	ProfileRef     *string          `json:"profile_ref" validate:"omitempty,min=1,max=64"`
	BasePrice      *int64           `json:"base_price" validate:"omitempty,gt=0,lte=10000000"`
	Status         *string          `json:"status" validate:"omitempty,oneof=published archived"`
	// Margin is Admin-owned (API-CATALOG-004) and has no meaning on this route. It is
	// declared only so the decoder surfaces it: the handler refuses a body that
	// carries one with 403 (AC-CATALOG-010) instead of dropping the field silently.
	// It is not part of the published body schema.
	Margin json.RawMessage `json:"margin" swaggerignore:"true"`
}

// ProductResponse is the Provider and Admin view of a Product (API-CATALOG-001,
// API-CATALOG-002, API-CATALOG-004). Margin is the effective dealer margin —
// the override when present, otherwise the Provider default — and FinalPrice is
// the amount the Wallet is charged.
type ProductResponse struct {
	ID             uint            `json:"id"`
	Name           string          `json:"name"`
	Specifications []Specification `json:"specifications"`
	ProfileRef     string          `json:"profile_ref"`
	BasePrice      int64           `json:"base_price"`
	Margin         int64           `json:"margin"`
	FinalPrice     int64           `json:"final_price"`
	Currency       string          `json:"currency"`
	Status         string          `json:"status"`
}

// SetProviderMarginRequest is API-CATALOG-003. Margin is required so an omitted
// field cannot silently keep the old value; the service checks it against the
// configured bounds.
type SetProviderMarginRequest struct {
	Margin *int64 `json:"margin" validate:"required"`
}

type ProviderMarginResponse struct {
	ProviderID uint  `json:"provider_id"`
	Margin     int64 `json:"margin"`
}

// SetProductMarginRequest is API-CATALOG-004. The margin is kept as raw JSON so
// an explicit `null` (clear the override, restoring the Provider default) is
// distinguishable from an absent field, which `required` rejects.
type SetProductMarginRequest struct {
	Margin json.RawMessage `json:"margin" validate:"required" swaggertype:"integer" extensions:"x-nullable"`
}

// PriceSnapshot is the price rule's answer for one Product: the three numbers an
// Order stores and nothing else (REQ-CATALOG-002). Every value here is fixed at the
// instant the price was read, which is what makes it safe to snapshot; a name or a
// status would not be.
type PriceSnapshot struct {
	BasePrice  int64
	Margin     int64
	FinalPrice int64
}

// PriceQuote is what checkout reads: the PriceSnapshot to store, plus the live facts
// it decides availability on and renders — the Product and Provider the price belongs
// to, their names, and the Product's status. Only the Snapshot is persisted, so a
// later rename does not rewrite what a past Order was charged.
type PriceQuote struct {
	Snapshot      PriceSnapshot
	ProductID     uint
	ProviderID    uint
	ProductName   string
	ProductStatus string
	// ProfileRef is the router profile the Product declared, copied onto the
	// credential at checkout so a later Product edit cannot change what an
	// already-paid Order is provisioned into.
	ProfileRef   string
	ProviderKey  string
	ProviderName string
}

// StorefrontResponse is API-STORE-001. It is an explicit allow-list projection:
// no base price, margin, bank detail, adapter configuration, or provisioning
// token can leak by adding a field to the Product aggregate (AC-STORE-003).
type StorefrontResponse struct {
	Provider       StorefrontProvider `json:"provider"`
	SalesSuspended bool               `json:"sales_suspended"`
	Products       []ProductSummary   `json:"products"`
}

type StorefrontProvider struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ProductSummary is the customer-facing Product. Purchasable is false while the
// Provider's sales are suspended, but the Product is still listed (AC-STORE-004).
type ProductSummary struct {
	ID             uint            `json:"id"`
	Name           string          `json:"name"`
	Specifications []Specification `json:"specifications"`
	FinalPrice     int64           `json:"final_price"`
	Currency       string          `json:"currency"`
	Purchasable    bool            `json:"purchasable"`
}
