package entity

import "time"

// OrderStatus is the closed lifecycle an Order moves through. Checkout writes
// paid, cancellation writes canceled (only while paid), and provisioning writes
// the later states (T-008). The set is closed, so GLOSSARY.md must name each value.
type OrderStatus string

// The vocabulary below is the closed set the contract publishes.
//
// glossary: **Order Status**
const (
	OrderStatusPaid         OrderStatus = "paid"
	OrderStatusProvisioning OrderStatus = "provisioning"
	OrderStatusActive       OrderStatus = "active"
	OrderStatusExpired      OrderStatus = "expired"
	OrderStatusRejected     OrderStatus = "rejected"
	// The contract fixes this wire value's spelling.
	OrderStatusCanceled     OrderStatus = "cancelled" //nolint:misspell
	OrderStatusManualReview OrderStatus = "manual_review"
)

func (s OrderStatus) String() string { return string(s) }

// Uncredited reports whether a paid Order still owes its Provider an earning. The
// states are the ones an acknowledgement can leave for active, so the same set
// answers "what is pending" and "what may still be applied" (ADR 0004,
// AC-SETTLE-002). It is a predicate on the value so the Order repository, the
// result sink, and the settlement read cannot drift apart.
func (s OrderStatus) Uncredited() bool {
	for _, candidate := range UncreditedStatuses() {
		if s == candidate {
			return true
		}
	}
	return false
}

// UncreditedStatuses is the closed set above, built fresh so a caller cannot
// mutate the vocabulary a query reads.
func UncreditedStatuses() []OrderStatus {
	return []OrderStatus{
		OrderStatusPaid,
		OrderStatusProvisioning,
		OrderStatusManualReview,
	}
}

// Refundable reports whether Customer Service may refund this Order: it was
// accepted past the pre-dispatch cancel window and has not already been
// refunded. A paid Order is still cancellable by its owner and a canceled or
// rejected Order has already returned the money (API-CS-002).
func (s OrderStatus) Refundable() bool {
	for _, candidate := range RefundableStatuses() {
		if s == candidate {
			return true
		}
	}
	return false
}

// RefundableStatuses is the closed set above, built fresh so a caller cannot
// mutate the vocabulary a query reads.
func RefundableStatuses() []OrderStatus {
	return []OrderStatus{
		OrderStatusProvisioning,
		OrderStatusActive,
		OrderStatusExpired,
		OrderStatusManualReview,
	}
}

// FailureKind is why an Order stopped awaiting provisioning. It is written only
// on the rejection path, so a support read can tell a Provider refusal from a
// retry window that merely ran out (which writes no failure kind).
type FailureKind string

const (
	// FailureKindProviderRejected is the one definitive refusal: the Provider
	// answered that it will not issue the credential (AC-ORDER-010).
	FailureKindProviderRejected FailureKind = "provider_rejected"
)

func (k FailureKind) String() string { return string(k) }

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
	// FailureKind is set by the definitive-rejection write and by no other
	// transition. It is internal: the Order body the contract publishes does not
	// carry it.
	FailureKind string `json:"-" gorm:"size:40"`
	// IdempotencyKey claims one checkout intent per Account. The second half of
	// the unique index is in the tag above.
	IdempotencyKey string `json:"idempotency_key" gorm:"size:128;not null;uniqueIndex:idx_orders_account_idempotency,priority:2"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Order) TableName() string { return "orders" }

// CheckoutIntent is the pair an idempotency key is scoped to: the Product and the
// Captive Session one checkout asked for. A reused key is a replay only while both
// match, so the two travel as one value rather than as two arguments a caller could
// transpose.
type CheckoutIntent struct {
	ProductID        uint
	CaptiveSessionID string
}

// MatchesIntent reports whether this Order came from the checkout intent a reused
// key is being applied to. It is the one place that question is answered, so the
// replay read and the lost-key race cannot disagree about it (AC-ORDER-004).
func (o *Order) MatchesIntent(intent CheckoutIntent) bool {
	return o.ProductID == intent.ProductID &&
		o.CaptiveSessionID == intent.CaptiveSessionID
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
