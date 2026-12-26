package entity

import "time"

// OrderStatus is the closed lifecycle an Order moves through. Checkout writes
// paid; provisioning writes the later states (T-008), and cancellation is only
// possible while paid.
type OrderStatus string

const (
	OrderStatusPaid         OrderStatus = "paid"
	OrderStatusProvisioning OrderStatus = "provisioning"
	OrderStatusActive       OrderStatus = "active"
	OrderStatusExpired      OrderStatus = "expired"
	OrderStatusRejected     OrderStatus = "rejected"
	OrderStatusCancelled    OrderStatus = "cancelled"
	OrderStatusManualReview OrderStatus = "manual_review"
)

func (s OrderStatus) String() string { return string(s) }

// IsValid reports whether the value is one of the statuses the API contract
// declares. Clients must treat the set as closed.
func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderStatusPaid, OrderStatusProvisioning, OrderStatusActive, OrderStatusExpired,
		OrderStatusRejected, OrderStatusCancelled, OrderStatusManualReview:
		return true
	default:
		return false
	}
}

// Order is the paid purchase of one Product for one Captive Session. The three
// price columns are the snapshot taken at checkout: a later margin or base-price
// change never rewrites them (REQ-CATALOG-002). The unique
// (account_id, idempotency_key) index is what makes a repeated checkout return
// the stored Order instead of charging twice.
type Order struct {
	ID        uint `json:"id" gorm:"primaryKey"`
	AccountID uint `json:"account_id" gorm:"not null;index;uniqueIndex:idx_orders_account_idempotency,priority:1"`
	// ProviderID and ProductID are denormalized onto the Order so a read does not
	// have to re-resolve them; ProductID also survives an archived Product.
	ProviderID       uint   `json:"provider_id" gorm:"not null;index"`
	ProductID        uint   `json:"product_id" gorm:"not null;index"`
	CaptiveSessionID string `json:"captive_session_id" gorm:"size:32;not null;index"`
	// BasePrice, Margin, and FinalPrice are the Storefront's displayed price at
	// the instant checkout ran.
	BasePrice  int64       `json:"base_price" gorm:"not null"`
	Margin     int64       `json:"margin" gorm:"not null"`
	FinalPrice int64       `json:"final_price" gorm:"not null"`
	Status     OrderStatus `json:"status" gorm:"size:20;not null;default:paid"`
	// IdempotencyKey claims one checkout intent per Account. The second half of
	// the unique index is in the tag above.
	IdempotencyKey string `json:"idempotency_key" gorm:"size:128;not null;uniqueIndex:idx_orders_account_idempotency,priority:2"`
	// FailureKind is written by the provisioning settlement path (T-008); checkout
	// never sets it.
	FailureKind string `json:"failure_kind,omitempty" gorm:"size:40"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Order) TableName() string { return "orders" }

// MatchesIntent reports whether this Order came from the checkout intent a reused
// key is being applied to: the same Product in the same Captive Session. It is the
// one place that question is answered, so the replay read and the lost-key race
// cannot disagree about it (AC-ORDER-004).
func (o *Order) MatchesIntent(productID uint, captiveSessionID string) bool {
	return o.ProductID == productID && o.CaptiveSessionID == captiveSessionID
}

// OrderEvent is one appended timeline row. It is immutable: the service writes
// the row that records a status change in the same transaction as the change
// itself, so the history cannot disagree with the Order.
type OrderEvent struct {
	ID      uint        `json:"id" gorm:"primaryKey"`
	OrderID uint        `json:"order_id" gorm:"not null;index"`
	Status  OrderStatus `json:"status" gorm:"size:20;not null"`
	Note    string      `json:"note" gorm:"size:500"`
	At      time.Time   `json:"at" gorm:"not null;index"`
}

func (OrderEvent) TableName() string { return "order_events" }
