package dto

import (
	"bytes"
	"encoding/json"
	"errors"
)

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
}

// UpdateProductRequest is API-CATALOG-002. Every field is optional so a PATCH is
// a partial update; status may only move to `published` or `archived`. A `margin`
// field in the body is not part of this DTO: it is Admin-owned and its presence
// is ignored, never written by a Provider.
type UpdateProductRequest struct {
	Name           *string          `json:"name" validate:"omitempty,min=3,max=120"`
	Specifications *[]Specification `json:"specifications" validate:"omitempty,max=10,dive"`
	ProfileRef     *string          `json:"profile_ref" validate:"omitempty,min=1,max=64"`
	BasePrice      *int64           `json:"base_price" validate:"omitempty,gt=0,lte=10000000"`
	Status         *string          `json:"status" validate:"omitempty,oneof=published archived"`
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

// ErrInvalidMargin reports a margin field that is present but neither a number
// nor `null`. An absent field never reaches the parser: `required` rejects it.
var ErrInvalidMargin = errors.New("margin must be an integer or null")

// Value parses the margin the request carries: nil means "clear the override",
// which is how the service already spells it. The transport-level shape (null or a
// number) stays here, so the handler never interprets JSON.
func (r *SetProductMarginRequest) Value() (*int64, error) {
	raw := bytes.TrimSpace(r.Margin)
	if bytes.Equal(raw, []byte("null")) {
		// nil margin with no error is API-CATALOG-004's "clear the override", not an
		// invalid value.
		return nil, nil //nolint:nilnil // null is the contract's clear instruction
	}
	var margin int64
	if err := json.Unmarshal(raw, &margin); err != nil {
		return nil, ErrInvalidMargin
	}
	return &margin, nil
}

// PriceSnapshot is what an Order stores about the price it was charged: the same
// base price, effective margin, and final price the Storefront showed
// (REQ-CATALOG-002), plus the Product and its Provider so checkout does not have to
// re-read the Product to learn who sells it. It is not a public body —
// order.service persists it (T-007) — so it carries no validation tags.
type PriceSnapshot struct {
	ProductID  uint   `json:"product_id"`
	ProviderID uint   `json:"provider_id"`
	BasePrice  int64  `json:"base_price"`
	Margin     int64  `json:"margin"`
	FinalPrice int64  `json:"final_price"`
	Currency   string `json:"currency"`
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
