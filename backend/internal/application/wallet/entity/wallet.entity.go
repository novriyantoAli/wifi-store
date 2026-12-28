package entity

import "time"

// OwnerType distinguishes the two kinds of ledger owner a single table serves:
// an Account's Wallet and a Provider's Balance (ADR 0004).
type OwnerType string

const (
	OwnerTypeAccount  OwnerType = "account"
	OwnerTypeProvider OwnerType = "provider"
)

func (t OwnerType) String() string { return string(t) }

// LedgerOwner names one owner of ledger entries. Passing the pair as a value
// keeps every repository signature from carrying two same-shaped arguments that
// a caller could transpose.
type LedgerOwner struct {
	Type OwnerType
	ID   uint
}

// AccountOwner names an Account's Wallet, and ProviderOwner a Provider's Balance.
// Every caller builds the pair through these two constructors, so the owner type
// and the id cannot be paired wrong.
func AccountOwner(id uint) LedgerOwner {
	return LedgerOwner{Type: OwnerTypeAccount, ID: id}
}

func ProviderOwner(id uint) LedgerOwner {
	return LedgerOwner{Type: OwnerTypeProvider, ID: id}
}

// LedgerKind is the reason a movement exists. Kinds that reference a source
// aggregate are idempotent through the table's unique key; reversal and
// adjustment are compensating entries rather than mutations of an earlier row.
type LedgerKind string

const (
	// KindTopUp credits a Wallet from a paid gateway Top-Up.
	KindTopUp LedgerKind = "topup"
	// KindCheckout debits a Wallet when an Order is paid.
	KindCheckout LedgerKind = "checkout"
	// KindEarning credits a Provider Balance with an Order's base price once
	// provisioning is accepted (ADR 0004).
	KindEarning LedgerKind = "earning"
	// KindReversal reverses an earlier Provider earning and may take a Provider
	// Balance negative (ADR 0004).
	KindReversal LedgerKind = "reversal"
	// KindRefund returns a canceled Order's final price to the paying Account's
	// Wallet. It is positive, because the Account paid the Order: no Provider
	// credit is being taken back, so a refund never makes a balance negative.
	KindRefund LedgerKind = "refund"
	// KindAdjustment is an attributed Customer-Service correction.
	KindAdjustment LedgerKind = "adjustment"
)

func (k LedgerKind) String() string { return string(k) }

// ReferenceType names the aggregate a movement points at.
type ReferenceType string

const (
	// ReferenceTypeTopUp names a Top-Up as the source of an entry.
	ReferenceTypeTopUp ReferenceType = "topup"
	// ReferenceTypeOrder names an Order as the source of an entry.
	ReferenceTypeOrder ReferenceType = "order"
	// ReferenceTypeAdjustment names a Customer-Service correction.
	ReferenceTypeAdjustment ReferenceType = "adjustment"
)

func (t ReferenceType) String() string { return string(t) }

// Currency is a ledger amount's unit. The marketplace settles in IDR only.
type Currency string

const (
	// CurrencyIDR is the only currency the marketplace settles in.
	CurrencyIDR Currency = "IDR"
)

func (c Currency) String() string { return string(c) }

// LedgerEntry is one append-only movement in the ledger. There is no stored
// balance anywhere: a balance is SUM(amount) over an owner's entries. Amount is
// signed - a credit or a refund is positive, a debit or a Provider's earning
// reversal negative - so the sum is the balance and a negative Provider Balance is
// representable (ADR 0004).
//
// The unique key makes writing the same money twice impossible: one owner can
// have at most one entry of a kind for a given reference. A replaying gateway
// callback or acknowledgement therefore collides instead of crediting again.
type LedgerEntry struct {
	ID        uint       `json:"id" gorm:"primaryKey"`
	OwnerType OwnerType  `json:"owner_type" gorm:"size:20;not null;uniqueIndex:idx_ledger_entries_owner_reference,priority:1"`
	OwnerID   uint       `json:"owner_id" gorm:"not null;uniqueIndex:idx_ledger_entries_owner_reference,priority:2"`
	Kind      LedgerKind `json:"kind" gorm:"size:20;not null;uniqueIndex:idx_ledger_entries_owner_reference,priority:5"`
	Amount    int64      `json:"amount" gorm:"not null"`
	Currency  Currency   `json:"currency" gorm:"size:3;not null;default:IDR"`

	ReferenceType ReferenceType `json:"reference_type" gorm:"size:40;not null;uniqueIndex:idx_ledger_entries_owner_reference,priority:3"`
	ReferenceID   uint          `json:"reference_id" gorm:"not null;uniqueIndex:idx_ledger_entries_owner_reference,priority:4"`

	// AvailableAt delays a Provider earning until a hold passes. Nil means
	// immediately available.
	AvailableAt *time.Time `json:"available_at,omitempty"`
	// ActorID is the operator who caused an adjustment. Nil for system money.
	ActorID *uint  `json:"actor_id,omitempty"`
	Memo    string `json:"memo,omitempty" gorm:"size:500"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (LedgerEntry) TableName() string { return "ledger_entries" }
