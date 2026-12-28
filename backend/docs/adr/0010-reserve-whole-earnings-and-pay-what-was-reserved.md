# 0010. Reserve whole earnings, and pay exactly what was reserved

- **Status**: Accepted
- **Date**: 2026-12-27
- **Deciders**: Engineering (`T-009`)
- **Related ADRs**: [0004](0004-credit-provider-earnings-at-provisioning.md),
  [0008](0008-report-a-write-that-matched-nothing.md),
  [0002](0002-context-carried-transaction-seam.md)
- **Diagram**: [0003. Marketplace funds model](../diagram/0003-marketplace-funds-model.md)

## Context

[ADR 0004](0004-credit-provider-earnings-at-provisioning.md) decided that a withdrawal claims
specific earnings so the same money cannot be requested twice, and the design's `withdrawal_claims`
table stores exactly two facts: which withdrawal, and which ledger entry. It has no amount column.

That shape leaves one question open, and the contract does not answer it: a Provider asks for an
amount, while the reservation works in whole entries, whose amounts are base prices and rarely
divide an arbitrary request. Three forces pull on the answer.

- The record must balance. Whatever the withdrawal pays, the money it reserves must be exactly that
  amount; a reservation larger than the payout leaves earnings the Provider can never withdraw
  again, and a reservation smaller than the payout promises money the ledger does not hold.
- The Provider cannot be paid more than it asked for. A request is an instruction, not a budget.
- The amount is the idempotency comparison. `API-SETTLE-002` answers `IDEMPOTENCY_CONFLICT` when a
  reused key names a different amount, so the stored amount and the requested amount must be the
  same number, or a legitimate repeat looks like a conflict.

Adding an amount to each claim would allow partial reservations, but that is a schema change to a
table the design already fixed, and it turns one claim into an amount that must be reconciled
against its entry.

## Decision

A withdrawal reserves **whole earnings**, oldest first, while the running total stays within the
requested amount. The reservation succeeds only when its total **equals** the requested amount and
that amount meets the configured threshold; otherwise the request answers `409 SETTLEMENT_BLOCKED`
and reserves nothing.

The withdrawal's `amount` is therefore the sum of the entries it claimed, which is exactly the
requested amount, and a rejection deletes the claims so the same entries become available again. A
reused idempotency key compares the stored amount to the requested one; the same amount is a `200`
that returns the stored withdrawal, a different one is `409 IDEMPOTENCY_CONFLICT`.

The reservation runs under the ledger owner's lock, and `withdrawal_claims.ledger_entry_id` is
unique on its own, so two simultaneous requests can serialize on the rows or collide on the index
but cannot both reserve the same earning (ADR 0004; the PostgreSQL proof stays with `T-013`).

## Consequences

**Positive**

- The ledger stays the only source of money: every claimed entry is paid out in full, and no
  reservation can strand a balance the Provider cannot withdraw.
- The stored amount is the paid amount is the requested amount, so the idempotency comparison, the
  response, and the bank instruction cannot disagree.
- No schema change: `withdrawal_claims` stays the two-column reservation ADR 0004 described.

**Negative / tradeoffs**

- A request must be expressible as a sum of whole available earnings. A Provider with one
  Rp300.000 earning cannot withdraw Rp150.000; it requests the whole earning. With uniform base
  prices this is every multiple of the base price, which is the common case, but an odd amount is
  refused rather than rounded.
- A Provider that wants "as much as possible" must name the total it can see, because a request
  below what whole entries can cover exactly is refused instead of partially served.
- The rule is load-bearing at the service boundary, so the message for "cannot cover exactly" is
  the only explanation a client sees; the contract states the code, not the arithmetic.

**Neutral**

- The reservation is FIFO by earning instant, so a Provider's oldest money is paid first.
- A reversal that arrives after an earning was claimed is `T-010`'s problem; the derivation already
  pairs a reversal with its earning, claimed or not, so the debt is represented when that path
  lands.

## Alternatives considered

- **Reserve entries until the total covers the amount, and pay the covered total** — rejected: the
  Provider receives more than it asked for, and the response amount silently differs from the
  request.
- **Reserve entries until the total stays below the amount, and pay the reserved total** — rejected:
  a Provider with one large earning and a small request reserves nothing, or loses the difference
  when the reservation is whole and the payment is smaller.
- **Add an amount column to `withdrawal_claims` and allow partial claims** — rejected for this
  version: it widens the table the design fixed, and a partial claim must be reconciled against its
  entry on every read, release, and refund.
- **Require the request to equal the whole available balance** — rejected: the contract allows any
  amount at or above the threshold and at or below available, so a provider with more than the
  threshold could never take out only what it needs.
- **Let the repository pick the claims** — rejected by ADR 0008's ownership rule: the service
  decides the policy, the repository writes what it is handed.
