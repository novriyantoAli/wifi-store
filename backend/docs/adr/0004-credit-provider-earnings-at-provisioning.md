# 0004. Credit provider earnings at provisioning and hold settlement before payout

- **Status**: Accepted
- **Date**: 2026-12-23
- **Deciders**: Product owner (grill session), engineering
- **Related ADRs**: [0003](0003-serve-captive-checkout-on-the-web.md),
  [0005](0005-provision-through-a-provider-adapter-port.md)
- **Diagram**: [0003. Marketplace funds model](../diagram/0003-marketplace-funds-model.md)

## Context

The marketplace takes the customer's money and owes the Provider its share. Three questions have to
be answered together, because each one constrains the others: when does the customer's balance move,
when does the Provider's share become real, and when may the Provider take it out.

The forces are asymmetric. The customer's money is certain and reversible (support refunds, failed
provisioning), while the Provider's service may or may not have been delivered: a credential can be
issued and never used, or issued and immediately rejected by a router whose profile disappeared. The
service has no usage data from routers — it never sees a login — so "delivered" has to mean something
it can actually observe. The existing `payment` table is an example stub with an amount, a status,
and a user id: no balance, no ledger, no counterparty.

Provider money cannot be clawed back from a bank account the service does not control, so any design
where the Provider is paid early pushes reversal risk onto the dealer.

## Decision

All money is an append-only ledger of integer IDR entries, one table, two owner kinds: an Account's
Wallet and a Provider's Balance.

The customer's Wallet is debited in the same transaction that creates the Order, and refunds are
compensating entries rather than deletions. The Provider is credited with the Product's **base
price** only — the dealer margin never becomes Provider earnings — and only when the Provider
**accepts provisioning**, never when the customer pays. An Order that is paid but still provisioning
appears as a pending amount, not as a balance.

Credited earnings become available after a hold (seven days by default), are withdrawn only above a configured
threshold, and only an Admin approves a withdrawal. Requesting a withdrawal claims specific entries so
the same earning cannot be requested twice; rejecting releases them. A refund after credit writes a
reversal that may take the Provider Balance negative, in which case further withdrawals are blocked
and later earnings pay the debt down.

Wallet-to-Wallet Transfer is deliberately out of the first version: it makes the dealer a money
transmitter with KYC, limits, and dispute duties that no revenue yet justifies.

## Consequences

**Positive**
- Every balance is derivable from entries, so any discrepancy is a missing or duplicated entry, not a
  lost update.
- A failed Order never injects earnings, so no clawback path is needed for the common failure.
- The Provider sees pending, held, available, and claimed separately, which answers its own "when do
  I get paid" question without support.
- Claims make concurrent withdrawal requests safe without a mutable balance column.

**Negative / tradeoffs**
- The Provider's balance moves later than its service does, which Providers notice and ask about; the
  pending figure is the answer, not a fix.
- A refund after a payout is a debt. The service can only refuse future withdrawals, so a Provider
  that disappears owning money is a loss, not a recoverable claim.
- The hold is a policy bet: shorter risks paying refundable money, longer postpones the
  moment a Provider trusts the marketplace, and the default lives in configuration rather than in
  code.
- A Provider is paid for an issued credential even when the customer never logged in, because the
  marketplace has no way to observe otherwise; disputes about unused vouchers are decided by the
  Provider's own router logs.
- A second money-shaped table now coexists with the example `payments` table until the example is
  retired.

**Neutral**
- All amounts are integers; there is no minor unit and no rounding rule to argue about.
- Top-Up money enters only through a signed gateway callback, so the ledger never depends on a client
  asserting payment.

## Alternatives considered

- **Credit the Provider when the customer pays** — rejected: every later rejection becomes a reversal,
  and a Provider who already withdrew must be chased for money the service cannot take back.
- **Pay only for observed logins (usage accounting)** — rejected: it requires every Provider to turn on
  accounting or RADIUS, which is the onboarding burden the provisioning design exists to avoid, and
  the absence of a login is not evidence of no service.
- **Batch settlement with periodic reconciliation reports** — rejected for the first version: it adds a
  cutoff process, a report artefact, and a second path for one-off corrections before a single
  Provider has sold anything; availability-on-request with an Admin gate is the same control with less
  machinery.
- **Instant bank transfer per Order** — rejected: per-transaction fees can exceed the margin, and
  daily reconciliation becomes mandatory work.
- **An external wallet provider holding the balance** — rejected: the marketplace would lose the ledger
  it needs to compute margins and settle Providers, and refunds would be someone else's queue.
