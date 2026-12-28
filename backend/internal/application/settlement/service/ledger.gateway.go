package service

import (
	"context"

	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
	walletRepository "vibe-ddd-golang/internal/application/wallet/repository"
)

// LedgerReader is the slice of the Provider ledger a balance read and a
// reservation need: the entries, and the owner lock that serializes a withdrawal
// against a concurrent earning. Keeping it an interface means settlement depends
// on that contract rather than on the whole ledger repository.
type LedgerReader interface {
	ListEntries(
		ctx context.Context, owner walletEntity.LedgerOwner,
	) ([]walletEntity.LedgerEntry, error)
	LockOwner(ctx context.Context, owner walletEntity.LedgerOwner) error
}

// NewLedgerReader adapts the ledger repository to the port above. Fx matches
// exact types, so this binding is what makes the graph buildable.
func NewLedgerReader(repo walletRepository.LedgerRepository) LedgerReader { return repo }
