package entity

import (
	"time"

	"vibe-ddd-golang/internal/pkg/portals"
)

// CaptiveSession is the walled-garden visit a Storefront is rendered into
// (REQ-STORE-002). It is written before anyone is authenticated: the router
// reported the client's MAC and IP to the page, the page posts them here, and the
// id this row answers with is the only identity the portal has until checkout
// attaches an Order.
//
// The row stores what the page may never read back. The MAC, the IP, and the raw
// User-Agent are kept for the re-bind rule and for support; AC-STORE-009 makes
// them absent from every unauthenticated response, so each one is tagged json:"-"
// rather than merely left out of a DTO.
type CaptiveSession struct {
	// ID is the opaque session id (idgen "cs_…"). It is the whole authorization
	// for API-STORE-003 and API-STORE-004, so it encodes nothing: no Provider, no
	// client address, no expiry.
	ID string `json:"id" gorm:"size:32;primaryKey"`
	// ProviderID is the Provider whose Storefront the page is showing. It is set
	// when the session opens and no later write names it.
	ProviderID uint `json:"provider_id" gorm:"not null;index:idx_captive_sessions_provider_id"`
	// PortalRuntime is what the User-Agent classified as. It is the only source of
	// handoff_allowed, which is derived (portals.Runtime.HandoffAllowed) rather
	// than stored, so the two can never disagree.
	PortalRuntime portals.Runtime `json:"portal_runtime" gorm:"size:32;not null"`
	// UserAgent is the raw header, stored for support and never returned.
	UserAgent string `json:"-" gorm:"size:512;not null;default:''"`
	// ClientMAC is the router-reported device address in lower-case colon form, so
	// the same device compares exactly on a re-bind.
	ClientMAC string `json:"-" gorm:"size:17;not null"`
	// ClientIP is the router-reported address, normalized through net.ParseIP.
	ClientIP string `json:"-" gorm:"size:45;not null"`
	// Rebinds counts the client-address changes this session has spent. It is
	// incremented in the statement that rewrites the address, against the budget
	// the service hands in (API-STORE-004).
	Rebinds int `json:"rebinds" gorm:"not null;default:0"`
	// ExpiresAt is when the session stops being usable. Checkout refuses it once
	// the instant has passed, and so does every read (AC-STORE-007).
	ExpiresAt time.Time `json:"expires_at" gorm:"not null;index:idx_captive_sessions_expires_at"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (CaptiveSession) TableName() string { return "captive_sessions" }
