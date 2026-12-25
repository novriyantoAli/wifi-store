package entity

import "time"

// ProductStatus is the publication lifecycle of a Product. A Product is visible
// to customers only while it is published and its Provider is approved; an
// archived Product stays readable for its accepted Orders but leaves the
// Storefront (REQ-CATALOG-001).
type ProductStatus string

const (
	ProductStatusDraft     ProductStatus = "draft"
	ProductStatusPublished ProductStatus = "published"
	ProductStatusArchived  ProductStatus = "archived"
)

func (s ProductStatus) String() string { return string(s) }

func (s ProductStatus) IsValid() bool {
	switch s {
	case ProductStatusDraft, ProductStatusPublished, ProductStatusArchived:
		return true
	default:
		return false
	}
}

// CurrencyIDR is the only currency the marketplace prices in; amounts are
// integers with no minor unit.
const CurrencyIDR = "IDR"

// Specification is one declared limit a Product's router profile fulfills, e.g.
// active period or speed. The marketplace records the declaration and does not
// police it (D14).
type Specification struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Specifications is the declared-facts list stored as one jsonb column. It is a
// value object: the Product owns the whole list, never a single specification.
type Specifications []Specification

// Product is the catalog aggregate: what a Provider sells, at what declared
// price, under which router profile. It stores no margin of its own: an optional
// override shadows the Provider's default, so a change to that default reaches
// every Product without an override (REQ-CATALOG-002).
type Product struct {
	ID         uint   `json:"id" gorm:"primaryKey"`
	ProviderID uint   `json:"provider_id" gorm:"not null;index"`
	Name       string `json:"name" gorm:"size:120;not null"`
	// Specifications is Provider-declared, so it is part of the aggregate and
	// sealed together with it (serializer writes a JSON document either way).
	Specifications Specifications `json:"specifications" gorm:"type:jsonb;not null;serializer:json"`
	// ProfileRef names the router profile a provisioning credential must use.
	ProfileRef string `json:"profile_ref" gorm:"size:64;not null"`
	// BasePrice is the Provider's declared price in IDR; the dealer margin is
	// added on top when the price is computed.
	BasePrice int64 `json:"base_price" gorm:"not null"`
	// MarginOverride shadows the Provider default for this Product only. Nil
	// means the Provider margin applies (D13).
	MarginOverride *int64        `json:"margin_override,omitempty"`
	Status         ProductStatus `json:"status" gorm:"size:20;not null;default:draft"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Product) TableName() string { return "products" }
