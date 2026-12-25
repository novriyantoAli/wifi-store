# 0006. Model providers as an aggregate with a membership-bound role

- **Status**: Accepted
- **Date**: 2026-12-23
- **Deciders**: Product owner (grill session), engineering
- **Related ADRs**: [0001](0001-phone-otp-auth-and-jwt-tokens.md),
  [0004](0004-credit-provider-earnings-at-provisioning.md)

## Context

A Provider is a business: it owns a bank account, a settlement balance, a catalogue, an adapter
configuration, and the switch that stops its sales. The people operating it are individuals who need
to sign in. The service already has exactly one identity mechanism — phone number, OTP-verified
registration, password login, lockout, rotating refresh sessions — and a `Role` claim with two values,
`customer` and `admin`, neither of which is enforced anywhere yet.

The marketplace also needs two staff positions with different powers: a Customer Service operator who
refunds within a limit, and an Admin who approves Providers, sets margins, and releases settlements.
Putting those powers on one role for convenience is how refund authority and payout authority end up
in the same hands.

Two designs were possible: give Providers their own identity and session machinery, or reuse the
account system and attach business data to it. The second is cheaper but leaves the question of what
the token actually proves about the caller's Provider.

## Decision

A Provider is an aggregate of its own: identity, legal and bank details, adapter configuration,
default margin, and the two switches. Its people are ordinary Accounts.

Membership is a table, not a claim: `provider_members` links one Account to one Provider, and a
`provider` Role always resolves its Provider through that row on every request. The token carries the
Role; it does not carry a Provider id that a client could spoof.

`customer_service` becomes a third role value with explicit, code-level limits: it may read Orders and
Wallets, refund and adjust up to a configured cap, and record manual top-ups. `admin` keeps approval,
margin, and settlement powers, and is the only role that can exceed the cap. A Provider User may never
approve its own Provider, set a margin, or decide its own withdrawal, and no role may act on another
Provider's resources.

The margin column of `providers` is written by the `catalog` domain, because the approved contract
gives the Admin margin operations to it (`API-CATALOG-003`, `API-CATALOG-004`) alongside the Product
override that shadows the same default. The write is narrow — `provider.repository.UpdateMargin`
touches that one column — and the Provider's own writes name their columns too, so no path can revert
a margin it read earlier. Splitting the margin operations back across two domains would put the
default and its override in different services for no gain; keeping the write narrow is what protects
the aggregate's other state.

## Consequences

**Positive**
- One authentication mechanism, one lockout policy, one session model, and one place where a person's
  credential lives.
- The Provider's money and catalogue belong to the business, not to whichever employee signed in, so
  staff turnover does not move a balance.
- Revoking a membership removes access immediately without touching the Account's login.
- Refund power and payout power are separated by role rather than by trust.
- Margin has one writer per path and one rule per price, so a decision, a Provider edit, or a Product
  update cannot silently change what a Product costs.

**Negative / tradeoffs**
- Every `provider` request costs one extra read to resolve the membership, and a missing row is a
  `403` that looks like an authorization bug rather than a configuration one.
- The `Role` enum grows, and per-role capability rules live in code and route groups, not in a policy
  table; adding a fifth role later means editing middleware.
- One membership per person means an operator of two Providers needs two Accounts, which the service
  will eventually have to allow.
- Customer Service and Admin can both move money, so audit depends on the actor id stored on every
  entry, not on the role boundary alone.
- The token cannot be trusted for Provider scope, so a handler that forgets the middleware silently
  widens access; the middleware is therefore mandatory on the whole Provider route group.

**Neutral**
- `Provider.status` and the two switches are separate: approval is a lifecycle fact, while stop-selling
  and stop-paying are operational decisions.
- Approval is what grants `Role=provider`, so the applicant's Account is an ordinary customer until an
  Admin decides.
- Provider data never appears in the Account's profile payload; it is read through the Provider's own
  endpoints.

## Alternatives considered

- **A separate Provider identity system** — rejected: it duplicates registration, OTP, password
  storage, lockout, and refresh rotation for no benefit, and creates a second place where a compromised
  password lives.
- **`Role=provider` plus a `provider_id` claim in the token** — rejected for scope: a claim is
  client-reachable state with a long lifetime, so removing a membership would not take effect until
  the token expired; membership is read per request instead.
- **A single `admin` role with hidden menus for Customer Service duties** — rejected: the powers differ
  in kind (money movement versus platform decisions), and a menu is not an authorization boundary.
- **Full RBAC with a permission table** — rejected for the first version: four roles and a handful of
  fixed operations do not justify a policy engine, and a policy engine that is wrong is harder to
  review than four route groups.
