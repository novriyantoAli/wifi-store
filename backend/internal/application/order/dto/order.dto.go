package dto

import "time"

// CheckoutRequest is API-ORDER-001's body. The idempotency key travels in the
// header, not here, so a body cannot name a different intent than the key did.
// The bounds on both fields live in the service, so a caller that skips the HTTP
// seam cannot store a session id the contract refuses.
type CheckoutRequest struct {
	ProductID        uint   `json:"product_id" validate:"required"`
	CaptiveSessionID string `json:"captive_session_id" validate:"required"`
}

// CancelRequest is API-ORDER-002's optional body. The reason is recorded on the
// timeline and is the only client-supplied field; the service owns its bound.
type CancelRequest struct {
	Reason string `json:"reason"`
}

// OrderProduct is the purchased Product as an Order renders it. It deliberately
// carries only id and name: specifications, prices, and margin live on the Order
// snapshot, not here.
type OrderProduct struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// OrderProvider is the selling Provider as an Order renders it.
type OrderProvider struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// TimelineEntry is one ordered state change. note is empty when the transition
// needs no explanation.
type TimelineEntry struct {
	Status string    `json:"status"`
	At     time.Time `json:"at"`
	Note   string    `json:"note"`
}

// OrderResponse is the shared Order body (API-ORDER-001, API-ORDER-002). It is an
// explicit allow-list projection: internal columns, the raw idempotency key, and
// the credential (which arrives in T-008) are never rendered here.
type OrderResponse struct {
	ID               uint            `json:"id"`
	Status           string          `json:"status"`
	Product          OrderProduct    `json:"product"`
	Provider         OrderProvider   `json:"provider"`
	BasePrice        int64           `json:"base_price"`
	Margin           int64           `json:"margin"`
	FinalPrice       int64           `json:"final_price"`
	CaptiveSessionID string          `json:"captive_session_id"`
	Timeline         []TimelineEntry `json:"timeline"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// CancelResponse is API-ORDER-002's success body: the canceled Order plus the
// fact that the full price was returned to the Wallet.
type CancelResponse struct {
	OrderResponse
	Refunded bool `json:"refunded"`
}

// OrderListQuery is API-ORDER-004's query. Pagination defaults and bounds are
// applied by the service so a caller that skips HTTP cannot unboundedly scan.
type OrderListQuery struct {
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
	Status   string `form:"status"`
}

// CsOrderSearchQuery is API-CS-001's query: Customer Service may search across
// Accounts by the filters the contract names.
type CsOrderSearchQuery struct {
	AccountID  uint   `form:"account_id"`
	ProviderID uint   `form:"provider_id"`
	Status     string `form:"status"`
	Phone      string `form:"phone"`
	Page       int    `form:"page"`
	PageSize   int    `form:"page_size"`
}

// OrderFilter is the normalized search the repository receives. AccountID is
// also how API-ORDER-004 scopes its read to the owning Account.
type OrderFilter struct {
	AccountID  uint
	ProviderID uint
	Status     string
	Phone      string
	Page       int
	PageSize   int
}

// PageMeta is the pagination block shared by API-ORDER-004 and API-CS-001.
type PageMeta struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

// OrderListResponse is the shared list body for API-ORDER-004 and API-CS-001.
type OrderListResponse struct {
	Items []OrderResponse `json:"items"`
	Meta  PageMeta        `json:"meta"`
}

// RefundRequest is API-CS-002's body. The reason bound (5–300 characters after
// trimming) lives in the service, matching the other reason fields.
type RefundRequest struct {
	Reason string `json:"reason"`
}

// RefundResponse is API-CS-002's success body. Refunded is false when the Order
// had already been refunded, so a repeat returns the stored status and moves no
// money.
type RefundResponse struct {
	OrderID  uint   `json:"order_id"`
	Status   string `json:"status"`
	Refunded bool   `json:"refunded"`
}
