package dto

import "time"

// ClientAddress is the pair the router reported to the page — `$(mac)` and
// `$(ip)` in the hotspot template — and the page posts back. It is input only:
// no response carries it, because AC-STORE-009 makes the captured values absent
// from every unauthenticated body.
type ClientAddress struct {
	MAC string `json:"mac" validate:"required,max=17"`
	IP  string `json:"ip" validate:"required,max=45"`
}

// OpenSessionRequest is API-STORE-002. It has no runtime field on purpose: the
// Portal Runtime is classified from the User-Agent header, never from the body
// (AC-STORE-006), so a page cannot ask to be treated as a browser.
type OpenSessionRequest struct {
	// A short or malformed key answers the same NOT_FOUND as an unknown one:
	// API-STORE-002's failure table has no 400 for the key.
	ProviderKey string        `json:"provider_key" validate:"required"`
	Client      ClientAddress `json:"client" validate:"required"`
}

// SessionCreatedResponse is API-STORE-002's success body: the four fields the
// contract lists and nothing else. HandoffAllowed is derived from PortalRuntime
// (ADR 0003), so it is a projection rather than a stored fact.
type SessionCreatedResponse struct {
	SessionID      string    `json:"session_id"`
	PortalRuntime  string    `json:"portal_runtime"`
	HandoffAllowed bool      `json:"handoff_allowed"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// SessionStatusResponse is API-STORE-003. Order is a pointer with no `omitempty`,
// so "session live, no Order" marshals as `"order": null` — the shape the contract
// defines — instead of disappearing and making the field's absence ambiguous.
type SessionStatusResponse struct {
	SessionID      string        `json:"session_id"`
	PortalRuntime  string        `json:"portal_runtime"`
	HandoffAllowed bool          `json:"handoff_allowed"`
	ExpiresAt      time.Time     `json:"expires_at"`
	Order          *SessionOrder `json:"order"`
}

// SessionOrder is the projection API-STORE-003 shows: enough for the page to say
// what it is waiting for, plus the credential once the Order is active. store fills
// it from the port order.Module binds (T-007); it carries no provider-private field
// and no credential until the status read can resolve one (T-008).
type SessionOrder struct {
	ID         uint             `json:"id"`
	Status     string           `json:"status"`
	Product    SessionProduct   `json:"product"`
	Provider   SessionProvider  `json:"provider"`
	Credential *OrderCredential `json:"credential,omitempty"`
}

// SessionProduct is the customer-facing Product the Order bought.
type SessionProduct struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// SessionProvider is the Storefront identity of the selling Provider.
type SessionProvider struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// OrderCredential is what the portal needs to log the device in. It is present
// only while the Order is active and only to the session that owns it
// (AC-ORDER-015, AC-ORDER-017).
type OrderCredential struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// RebindRequest is API-STORE-004. Only the new address is in the body; the session
// is identified by the path id.
type RebindRequest struct {
	Client ClientAddress `json:"client" validate:"required"`
}

// RebindResponse is API-STORE-004's success body. RebindsRemaining counts the
// budget units the session has left after this call, so the page can hide the
// re-bind offer before the next attempt is refused.
type RebindResponse struct {
	SessionID        string `json:"session_id"`
	RebindsRemaining int    `json:"rebinds_remaining"`
}
