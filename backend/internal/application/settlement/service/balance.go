package service

import (
	"sort"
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
// reversal share it, which is how the view pairs them.
type ledgerReference struct {
	referenceType walletEntity.ReferenceType
	referenceID   uint
}

// earningView is one earning with its reversal already netted, so the split and
// the reservation cannot pair the two differently.
type earningView struct {
	entry *walletEntity.LedgerEntry
	net   int64
}

// ledgerView is one read of a Provider's ledger, built once per call: the paired
// earnings oldest first, the reversals no earning explains, any other kind (a
// future Customer-Service adjustment), and the instant availability is judged
// against. One view keeps the balance a Provider reads and the money a withdrawal
// reserves from disagreeing.
type ledgerView struct {
	earnings   []earningView
	unpaired   []walletEntity.LedgerEntry
	otherKinds []walletEntity.LedgerEntry
	claimed    map[uint]struct{}
	now        time.Time
}

func newLedgerView(
	entries []walletEntity.LedgerEntry, claimed map[uint]struct{}, now time.Time,
) ledgerView {
	// Every reversal is gathered first so pairing does not depend on the order the
	// ledger returned the entries in, and every reversal of one reference pairs
	// with its earning instead of the last one hiding the rest.
	reversals := make(map[ledgerReference][]*walletEntity.LedgerEntry)
	for i := range entries {
		if entries[i].Kind == walletEntity.KindReversal {
			ref := referenceOf(&entries[i])
			reversals[ref] = append(reversals[ref], &entries[i])
		}
	}
	paired := make(map[uint]struct{}, len(entries))

	view := ledgerView{claimed: claimed, now: now}
	for i := range entries {
		entry := &entries[i]
		if entry.Kind != walletEntity.KindEarning {
			continue
		}
		net := entry.Amount
		for _, reversal := range reversals[referenceOf(entry)] {
			net += reversal.Amount
			paired[reversal.ID] = struct{}{}
		}
		view.earnings = append(view.earnings, earningView{entry: entry, net: net})
	}
	for i := range entries {
		entry := &entries[i]
		switch entry.Kind {
		case walletEntity.KindEarning:
		case walletEntity.KindReversal:
			if _, ok := paired[entry.ID]; !ok {
				view.unpaired = append(view.unpaired, *entry)
			}
		default:
			view.otherKinds = append(view.otherKinds, *entry)
		}
	}
	// Oldest earning instant first, so the reservation pays the Provider's oldest
	// money first regardless of the order the ledger returned (ADR 0010). A nil
	// instant means no hold, so that earning is available immediately and counts
	// as oldest; the id breaks ties deterministically.
	sort.SliceStable(view.earnings, func(i, j int) bool {
		a, b := view.earnings[i].entry, view.earnings[j].entry
		switch {
		case a.AvailableAt == nil && b.AvailableAt == nil:
			return a.ID < b.ID
		case a.AvailableAt == nil:
			return true
		case b.AvailableAt == nil:
			return false
		case !a.AvailableAt.Equal(*b.AvailableAt):
			return a.AvailableAt.Before(*b.AvailableAt)
		default:
			return a.ID < b.ID
		}
	})
	return view
}

// totals splits the view into available, held, and claimed. An earning inside the
// hold is held; a claimed earning (and its reversal, claimed or not) is claimed;
// the rest is available. A reversal with no earning of its own, and any other
// kind, reduce or add to available, so the split always sums to the ledger total.
func (v ledgerView) totals() balanceTotals {
	var totals balanceTotals
	for _, earning := range v.earnings {
		switch {
		case v.isClaimed(earning.entry.ID):
			totals.claimed += earning.net
		case v.pastHold(earning.entry):
			totals.available += earning.net
		default:
			totals.held += earning.net
		}
	}
	for _, reversal := range v.unpaired {
		totals.available += reversal.Amount
	}
	for _, entry := range v.otherKinds {
		totals.available += entry.Amount
	}
	return totals
}

// claimable picks the earnings a withdrawal of exactly `amount` reserves: unclaimed
// available earnings oldest first, taken whole while the running total stays within
// the requested amount. The scan continues past an earning it cannot fit, so a
// later smaller earning can still complete the total. A claim is one whole
// earning, so an amount the entries cannot hit exactly reserves nothing (ADR 0010).
func (v ledgerView) claimable(amount int64) ([]uint, int64) {
	var entryIDs []uint
	var reserved int64
	for _, earning := range v.earnings {
		if v.isClaimed(earning.entry.ID) || !v.pastHold(earning.entry) {
			continue
		}
		if earning.net <= 0 || reserved+earning.net > amount {
			continue
		}
		entryIDs = append(entryIDs, earning.entry.ID)
		reserved += earning.net
		if reserved == amount {
			break
		}
	}
	return entryIDs, reserved
}

func (v ledgerView) isClaimed(entryID uint) bool {
	_, ok := v.claimed[entryID]
	return ok
}

// pastHold reports whether an earning's hold has passed. A nil instant means the
// earning is available immediately.
func (v ledgerView) pastHold(entry *walletEntity.LedgerEntry) bool {
	return entry.AvailableAt == nil || !entry.AvailableAt.After(v.now)
}

func balanceResponse(
	view ledgerView, entries []walletEntity.LedgerEntry, pending int64,
) *dto.ProviderBalanceResponse {
	totals := view.totals()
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
		// The contract's entry vocabulary is the two Provider money kinds; a
		// future adjustment kind still counts in the totals above.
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
