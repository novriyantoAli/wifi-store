package service

import (
	"time"

	"vibe-ddd-golang/internal/application/settlement/dto"
	walletEntity "vibe-ddd-golang/internal/application/wallet/entity"
)

// balanceTotals is the derived split of a Provider's ledger. None of the four
// numbers is stored; each read recomputes them from the same entries (ADR 0004).
type balanceTotals struct {
	available int64
	held      int64
	claimed   int64
}

// total is the whole ledger sum. A negative total is a Provider that owes the
// marketplace more than it has earned, which blocks withdrawals (AC-SETTLE-007).
func (t balanceTotals) total() int64 { return t.available + t.held + t.claimed }

// ledgerReference identifies the aggregate one entry points at. An earning and its
// reversal share it, which is how the derivation pairs them.
type ledgerReference struct {
	referenceType walletEntity.ReferenceType
	referenceID   uint
}

// deriveBalance splits a Provider's entries into available, held, and claimed.
// `available` is the sum of unclaimed earnings whose `available_at` has passed plus
// their reversal counterparts; `held` is the same sum for earnings still inside the
// hold; `claimed` is the net of earnings a live withdrawal reserved. Reversals with
// no earning of their own count as available, so no entry leaves the total.
func deriveBalance(
	entries []walletEntity.LedgerEntry, claimedEntryIDs map[uint]struct{}, now time.Time,
) balanceTotals {
	reversals := make(map[ledgerReference]*walletEntity.LedgerEntry)
	for i := range entries {
		if entries[i].Kind != walletEntity.KindReversal {
			continue
		}
		reversals[referenceOf(&entries[i])] = &entries[i]
	}
	paired := make(map[uint]struct{}, len(reversals))

	var totals balanceTotals
	for i := range entries {
		entry := &entries[i]
		switch entry.Kind {
		case walletEntity.KindEarning:
			net := entry.Amount
			if reversal, ok := reversals[referenceOf(entry)]; ok {
				net += reversal.Amount
				paired[reversal.ID] = struct{}{}
			}
			switch {
			case isClaimed(claimedEntryIDs, entry.ID):
				totals.claimed += net
			case pastHold(entry, now):
				totals.available += net
			default:
				totals.held += net
			}
		case walletEntity.KindReversal:
			// Reversals paired with an earning above already counted there; an
			// orphan reversal still reduces what the Provider can withdraw.
			if _, ok := paired[entry.ID]; !ok {
				totals.available += entry.Amount
			}
		default:
			totals.available += entry.Amount
		}
	}
	return totals
}

// claimablePrefix picks the ledger entries a withdrawal of exactly `amount`
// reserves: unclaimed available earnings oldest first, taken whole while the
// running total stays within the requested amount. An amount the whole earnings
// cannot hit exactly reserves nothing, because a claim is indivisible.
func claimablePrefix(
	entries []walletEntity.LedgerEntry, claimedEntryIDs map[uint]struct{},
	now time.Time, amount int64,
) ([]uint, int64) {
	reversals := make(map[ledgerReference]*walletEntity.LedgerEntry)
	for i := range entries {
		if entries[i].Kind == walletEntity.KindReversal {
			reversals[referenceOf(&entries[i])] = &entries[i]
		}
	}

	var entryIDs []uint
	var reserved int64
	for i := range entries {
		entry := &entries[i]
		if entry.Kind != walletEntity.KindEarning {
			continue
		}
		if isClaimed(claimedEntryIDs, entry.ID) || !pastHold(entry, now) {
			continue
		}
		net := entry.Amount
		if reversal, ok := reversals[referenceOf(entry)]; ok {
			net += reversal.Amount
		}
		if net <= 0 || reserved+net > amount {
			continue
		}
		entryIDs = append(entryIDs, entry.ID)
		reserved += net
		if reserved == amount {
			break
		}
	}
	return entryIDs, reserved
}

func balanceResponse(
	entries []walletEntity.LedgerEntry, claimedEntryIDs map[uint]struct{},
	now time.Time, pending int64,
) *dto.ProviderBalanceResponse {
	totals := deriveBalance(entries, claimedEntryIDs, now)
	res := &dto.ProviderBalanceResponse{
		Available: totals.available,
		Pending:   pending,
		Held:      totals.held,
		Claimed:   totals.claimed,
		Currency:  walletEntity.CurrencyIDR.String(),
		Entries:   make([]dto.BalanceEntry, 0, len(entries)),
	}
	for i := range entries {
		entry := &entries[i]
		if entry.Kind != walletEntity.KindEarning && entry.Kind != walletEntity.KindReversal {
			continue
		}
		res.Entries = append(res.Entries, dto.BalanceEntry{
			ID:          entry.ID,
			Kind:        entry.Kind.String(),
			Amount:      entry.Amount,
			OrderID:     entry.ReferenceID,
			AvailableAt: entry.AvailableAt,
		})
	}
	return res
}

func referenceOf(entry *walletEntity.LedgerEntry) ledgerReference {
	return ledgerReference{referenceType: entry.ReferenceType, referenceID: entry.ReferenceID}
}

func isClaimed(claimedEntryIDs map[uint]struct{}, entryID uint) bool {
	_, ok := claimedEntryIDs[entryID]
	return ok
}

// pastHold reports whether an earning's hold has passed. A nil instant means the
// earning is available immediately.
func pastHold(entry *walletEntity.LedgerEntry, now time.Time) bool {
	return entry.AvailableAt == nil || !entry.AvailableAt.After(now)
}
