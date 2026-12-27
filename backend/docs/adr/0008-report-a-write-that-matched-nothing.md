# 0008. Report a write that matched nothing, and carry its precondition from the service

- **Status**: Accepted
- **Date**: 2026-12-25
- **Deciders**: Engineering (second review round of `T-003`)
- **Related ADRs**: [0007](0007-let-catalog-write-the-admin-margin.md),
  [0006](0006-model-providers-as-an-aggregate-with-membership.md),
  [0002](0002-context-carried-transaction-seam.md),
  [0009](0009-answer-a-cancel-miss-from-the-scoped-row.md)

## Context

ADR 0007 made every write on the Provider and Product aggregates name the columns it touches, so one
operation cannot carry a stale value back over another's. That leaves a class of write whose query
can match no row, and until now every writer answered the miss differently:

- `provider.repository.Update` refused the write itself with a repository-owned `ErrNotPending`, so
  the Provider's approval rule lived in the data layer while the Product's equivalent lived in the
  service.
- `provider.repository.UpdateSwitches` and `UpdateMargin` reported success when they changed nothing,
  so a deleted row was indistinguishable from a write that landed.
- `catalog.repository.Update` answered a lost status race as `400 INVALID_PAYLOAD`, a code that says
  the request was malformed, while the same race one aggregate over answers `409`.
- No writer distinguished "the row is gone" from "the row moved on", so a deleted Product surfaced as
  a retryable conflict.

Four forces bound the answer: a client must be able to branch on the outcome (`api-contract.md` says
clients branch on `code`, never on `message`); the transition rules belong to the service, not the
repository (`golang-ddd-domain` file anatomy); a write of values already stored must stay a no-op
because `API-CATALOG-002` is repeatable; and the same code must hold on every driver the template
supports, which do not agree on what `RowsAffected` counts.

Terminology note: ADR 0007 says "Group" where `GLOSSARY.md` — the canonical source — says
**Provider**. The term is Provider.

## Decision

Every write on an aggregate answers a row it did not match through two repository errors, never
through a repository-owned business rule:

- the row no longer exists → `ErrProviderGone` / `ErrProductGone`, mapped to `404 NOT_FOUND`;
- the row exists but the precondition no longer holds → `ErrNotPending` / `ErrStatusChanged`, mapped
  to `409 CONFLICT`.

The precondition is a parameter of the write, set by the service from the state it read
(`Decide(ctx, provider, from)`), so the repository holds no transition rule and cannot disagree with
the service about one. A zero-row result is never taken as truth on its own: the write asks the row
before answering, because a write of the values already stored reports zero on drivers that count
changed rows, and an existing row that already holds the requested state is a no-op rather than a
conflict.

## Consequences

**Positive**
- One answer per outcome, shared by both aggregates: `404` for gone, `409` for a lost precondition,
  `200` for a no-op, so the catalog and provider contracts can no longer describe the same race
  differently.
- The transition rules are testable through the service alone, and a repository cannot silently
  enforce a rule its service contradicts.

**Negative / tradeoffs**
- A write that matches no row costs one extra existence read. It is paid only on the miss path, but
  it is a second round trip inside a transaction on the error path.
- Each write path now carries a precondition argument, so a caller that forgets to pass the state it
  read weakens the guard without failing to compile.

**Neutral**
- `products.margin_override` is a stored copy of an Admin margin, not a derived value. It cannot
  drift only because no write path names that column while writing something else (ADR 0007).
- The driver disagreement is recorded where it bites: `RowsAffected` counts changed rows on MySQL and
  matched rows on PostgreSQL and SQLite, which is why the exists-then-no-op check exists rather than a
  shorter `if result.RowsAffected == 0 { return ErrGone }`.

## Alternatives considered

- **Let each repository keep its own answer.** Rejected: the two aggregates already disagreed about
  the same lost race, and a client cannot branch on a code that changes per domain.
- **Return the driver's zero-row count as the truth.** Rejected: on MySQL a write of the values
  already stored is indistinguishable from a missing row, so a repeatable operation would answer
  `409`/`404` for a request that changed nothing.
- **Keep the precondition in the SQL only.** Rejected: that is where it started — the rule then lives
  in the repository, invisible to the service that is supposed to own it.
