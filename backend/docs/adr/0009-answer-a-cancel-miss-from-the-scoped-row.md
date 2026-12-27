# 0009. Answer a cancel miss from the scoped row, and treat the target state as an error

- **Status**: Accepted
- **Date**: 2026-12-27
- **Deciders**: Engineering (fourth review round of `T-007`)
- **Related ADRs**: [0008](0008-report-a-write-that-matched-nothing.md),
  [0007](0007-let-catalog-write-the-admin-margin.md),
  [0002](0002-context-carried-transaction-seam.md)

## Context

ADR 0008 fixed one answer per missed write: gone → `404`, precondition no longer holds → `409`, and —
its fourth force — "a write of the values already stored must stay a no-op", because `API-CATALOG-002`
is repeatable and MySQL reports zero changed rows for such a write.

Cancellation is a different shape of the same problem. `OrderRepository.CancelIfPaid` moves
`paid → cancelled` under a precondition the service read, and the same transaction then writes the
Wallet refund and a timeline row. Three forces pull against ADR 0008's no-op rule:

- A row that already holds `cancelled` is **reached by two different requests**: a repeat of a cancel
  that already succeeded, and a call that lost the conditional move to another cancel. Both must
  answer `API-ORDER-002`'s `200` with `refunded: false` — a `409` there contradicts the contract,
  and a silent no-op that lets the transaction continue would write a second refund.
- The re-read cannot use `db.RowExists`, the shared helper ADR 0008 introduced for "is the row gone":
  the Order read is scoped to the owning Account, or an Order id becomes probeable across Accounts.
- ADR 0008's driver argument does not apply to this statement. It sets the state column it filters on
  (`WHERE … AND status = ?from` / `SET status = 'cancelled'`), so a matched row is always a changed
  row on PostgreSQL, SQLite, and MySQL alike. The miss says "nothing matched", not "matched but did
  not change".

ADR 0008's own wording covers the miss but not the fourth case, and the design document described the
answer as "one error", which the code never did: it answers two.

## Decision

`OrderRepository.CancelIfPaid` answers a zero-row conditional move with two sentinels, never with a
business rule: `ErrOrderGone` when the row is absent under the calling Account, and
`ErrOrderPreconditionChanged` when the row still exists with another state. `explainCancelMiss`
re-reads the row scoped to `(id, account_id)` — not through `db.RowExists` — and reads no column it
does not use.

The service, not the repository, owns the classification: a re-read row in `cancelled` is a `200`
with `refunded: false`, and any row past `paid` is `409`. A row that already holds the target state
is therefore an **error** at the repository boundary rather than a silent no-op, because the caller's
transaction still carries a refund and a timeline row that the move did not earn. The unique index on
`(owner_type, owner_id, reference_type, reference_id, kind)` remains the backstop that makes a second
refund unwritable.

## Consequences

**Positive**
- One cancelled row answers both of `API-ORDER-002`'s success rows: the repeat and the lost race.
- A lost move cannot write a refund it did not earn; the miss stops the transaction instead of
  letting it continue on a no-op.
- The transition rule stays in the service, so the repository cannot disagree with it about what
  `cancelled` means (ADR 0008's ownership rule, unchanged).
- A future aggregate that needs the stored state to classify a miss has a worked precedent for
  scoping its own re-read rather than reaching for `db.RowExists`.

**Negative / tradeoffs**
- Two sentinels where ADR 0008's other aggregates have two as well, but the design text must say two:
  a document that says "one error" is now wrong.
- The miss path costs one extra read inside the caller's transaction, and the service costs a second
  read after rollback to build the `200` body.
- The `200` body is not assembled purely from the row: the Product and Provider names are read at
  read time (`API-ORDER-001`'s `Order` schema), so a failing catalog read can turn a documented `200`
  into `404`/`500`.
- The repeat short-circuit in the service is load-bearing. Without it the second cancel reaches the
  conditional move, which on MySQL reports zero changed rows and on PostgreSQL a match — so the rule
  must be tested through the service, not inferred from `RowsAffected`.

**Neutral**
- ADR 0008's "one answer per outcome" still holds: `404` gone, `409` moved, and this ADR adds what a
  row already in the target state means for a write whose transaction carries a side effect —
  instead of asserting the no-op case ADR 0008 inherited from the catalog's repeatable patch.
- A no-op remains correct for a write that carries no side effect (`catalog`'s repeatable update).
  The distinction is the caller's transaction, not the aggregate.

## Alternatives considered

- **Return a no-op and let the transaction continue** — rejected: the refund and the timeline row
  would be written by a call whose move did not land, which is a double refund whenever the unique
  index does not already hold the entry.
- **Answer every miss as `409`** — rejected: `API-ORDER-002` documents the lost race and the repeat as
  `200` with `refunded: false`, and a blanket `409` makes the contract's second and third success rows
  unreachable.
- **Let the repository return the classification** (`cancelMissOutcome`-style) — rejected in the
  third review round and again here: the transition rule then lives in the data layer, the repository
  decides a business outcome, and its only caller has to re-derive it anyway.
- **Use `db.RowExists` for the miss** — rejected: it cannot scope the existence check to the owning
  Account, so a foreign Order id would answer `409` where the contract answers `404`.
- **Make the cancel body read nothing** — rejected: the names in the `Order` body are read-time facts
  by contract (revision 8), so the answer has to read them somewhere.
