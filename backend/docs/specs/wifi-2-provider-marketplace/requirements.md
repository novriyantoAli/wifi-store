# Requirements: Provider Marketplace and Captive Checkout

- **Jira feature**: Unassigned — the package directory name was chosen by the product owner;
  no Jira feature exists yet
- **Status**: Approved
- **Revision**: 2
- **Owner**: Product owner (WiFi Store), backend
- **PRD references**: —
- **API contract**: [api-contract.md](api-contract.md) — Required
- **Related ADRs**: [0003](../../adr/0003-serve-captive-checkout-on-the-web.md),
  [0004](../../adr/0004-credit-provider-earnings-at-provisioning.md),
  [0005](../../adr/0005-provision-through-a-provider-adapter-port.md),
  [0006](../../adr/0006-model-providers-as-an-aggregate-with-membership.md)
- **Related diagrams**: [0001](../../diagram/0001-captive-checkout-to-provisioning.md),
  [0002](../../diagram/0002-order-and-credential-state-model.md),
  [0003](../../diagram/0003-marketplace-funds-model.md)

## Source Material

| Source | Reference | Used for |
|---|---|---|
| Design interview | Decisions `D01`–`D32`, 2026-12-23 | every business rule, status, code, and default |
| Existing spec | [wifi-1-phone-auth](../wifi-1-phone-auth/requirements.md) | Account, Login, OTP, Role, and envelope conventions |
| Existing code | `internal/application/auth/`, `internal/pkg/response/`, `internal/common/enum/` | authentication reuse, envelope, stable codes |
| Existing template | `KOPINETGO-2024/login.html`, `config/data/login.js`, `assets/voucher-client.js` | the page that becomes the Storefront |

| Decision | Rule it settles |
|---|---|
| `D01` | Actors are Customer, Provider, Customer Service, Admin |
| `D02` | A Provider publishes Products with its own specifications (active period, speed, quota) |
| `D03` | The dealer is the marketplace that hosts Providers and their Storefronts |
| `D04` | Wallet top-up is in scope; Transfer between Wallets is deferred to v2 |
| `D05` | Wallet balance lives in this backend and pays for Orders |
| `D06` | A Storefront lists only that Provider's Products; choosing one leads to checkout |
| `D07` | Access after payment uses a Captive Session token and a credential bound to the client, auto-submitted by the page |
| `D08` | Web checkout inside the walled garden is the primary path; app handoff only from a normal browser |
| `D09` | Portal Runtime is classified server-side and only `browser` may hand off |
| `D10` | The portal page stores nothing locally, never redirects off-site, and renders QR locally |
| `D11` | A credential may re-bind to a new MAC at most twice while its Order is valid |
| `D12` | The displayed price equals the charged price; it is base price plus dealer margin, with the breakdown at checkout |
| `D13` | Margin is a Provider default with per-Product override, snapshotted onto the Order |
| `D14` | A Provider declares the specifications and `profile_ref`; the Storefront shows only the final price |
| `D15` | Credentials are provisioned at Order payment, never as pre-provisioned stock |
| `D16` | Two provisioning adapters: Provider gRPC (synchronous) and RouterOS pull (periodic, ≤30 s) |
| `D17` | A credential is generated once and reused on retry; adapters upsert by username |
| `D18` | The Wallet is debited atomically with Order creation |
| `D19` | Only a definitive Provider rejection auto-refunds; timeouts are retried and never auto-refunded |
| `D20` | A Customer may cancel only before the Order is dispatched to the Provider |
| `D21` | Provider Balance is credited when provisioning is accepted, not when payment succeeds |
| `D22` | The Provider is paid for the issued credential, not for observed logins |
| `D23` | Seven-day hold, Rp100.000 withdrawal threshold, Admin approval, clawback from later earnings |
| `D24` | `sales_suspended` and `settlement_frozen` are independent switches |
| `D25` | `provider` Role is bound to one Provider; `customer_service` has bounded authority |
| `D26` | Admin approves identity, a bank account in the same name, adapter configuration, and one published Product |
| `D27` | Tripay is the payment gateway; QR is rendered locally and confirmed by a signed callback |
| `D28` | Checkout supports both Login and Registration through the existing auth API |
| `D29` | Top-up inside the portal renders the QR locally and is confirmed server-side |
| `D30` | An unapproved Provider is neither listed nor paid |
| `D31` | Credentials and private Provider data never reach logs or unauthenticated responses |
| `D32` | Values marked *provisional default* are configurable and reversible |

## Purpose

The WiFi Store stops being a single seller of vouchers and becomes the marketplace where hotspot
operators sell internet access. A Provider publishes internet Products; a Customer standing in a
Provider's captive portal sees that Storefront, pays from a Wallet in the WiFi Store, and walks
away with working internet without typing any credential. The dealer keeps the price list, the
ledger, and the settlement record, so neither side has to reconcile by hand.

## Actors

- **Customer** — buys Products. Owns a Wallet and a Login (phone number + password). May register
  from inside the captive portal.
- **Provider** — a hotspot operator. Publishes Products, serves a Storefront on its routers,
  receives a Provider Balance, and withdraws it through Settlement.
- **Provider User** — a person acting for one Provider, authenticated as an Account with the
  `provider` Role bound to that Provider.
- **Customer Service** — an operator of the dealer. Reads Orders and Wallets, refunds and adjusts
  balances within limits, and verifies manual top-ups.
- **Admin** — approves Providers, sets margins, approves Settlement, and operates the two Provider
  switches.
- **Payment gateway** — Tripay; produces a signed callback for paid top-ups.
- **Provider provisioning surface** — a Provider-hosted gRPC endpoint or the Provider's router
  pulling a provisioning script from this API.

## Definitions

- **Account** — the record owning a phone number, password, Role, and status (see
  [GLOSSARY.md](../../../../GLOSSARY.md)).
- **Wallet** — an Account's prepaid balance in IDR, paid for by Top-Ups.
- **Product** — a purchasable internet plan published by one Provider.
- **Storefront** — the list of one Provider's published Products as the portal presents them.
- **Captive Session** — a customer's unauthenticated presence at one hotspot, together with the
  **Portal Runtime** that presented the page.
- **Order** — a Customer's purchase of one Product, paid from the Wallet.
- **Provisioning** — placing an Order's Hotspot Credential at the Provider.
- **Provider Balance** — what a Provider has earned and may withdraw.
- **Settlement** — moving a Provider Balance to the Provider's bank account.

## Scope

### Included

- Provider application, Admin approval, and the two independent Provider switches.
- Product publication with Provider-declared specifications and a required router profile reference.
- Dealer margin as a Provider default with per-Product override, and price snapshotting on Orders.
- A public Storefront read for one Provider and a public Captive Session lifecycle.
- Checkout inside the captive portal using existing Login or Registration, paid from the Wallet.
- Wallet top-up through Tripay with a signed callback, plus manual top-ups recorded by Customer
  Service.
- Order creation with atomic Wallet debit, self-cancel before dispatch, and a stable state machine.
- Provisioning through two adapters with idempotent retries, credentials generated once and stored
  encrypted.
- Provider Balance accrual on accepted provisioning, a hold, a withdrawal threshold, Admin
  approval, and clawback.
- Customer Service and Admin surfaces for refunds, adjustments, approvals, and switches.
- An auditable Order timeline exposed to the Order owner and to Customer Service.

### Excluded

- Wallet-to-Wallet Transfer, its limits, KYC, and dispute handling (`D04`, v2).
- Usage or accounting data from routers, and pay-for-login settlement (`D22`, v2).
- RADIUS as a provisioning mechanism (v2).
- Making the Android application a required step; app handoff is best-effort (`D08`).
- Cart with multiple Products, coupons, refunds to the original payment rail, tax invoices.
- Granular RBAC, multiple users per Provider beyond the membership link, analytics exports.

## Assumptions

- An existing Account may hold any Role and still buy; purchasing is not restricted by Role.
- The dealer's price is authoritative for the customer; the Provider accepts that its Product is
  displayed at that price (`D12`).
- Provisioning is asynchronous for pull Providers, so an Order may be `provisioning` for up to one
  poll interval; the portal shows progress instead of an error (`D16`).
- A Provider's router enforces the access limits; the WiFi Store records the declared
  specifications and does not police them (`D14`).
- Tripay's callback is signed and reaches this backend directly; the customer's device never needs
  to reach Tripay (`D27`).
- Currency is IDR with no minor unit; every amount is a non-negative integer.

## Provisional Defaults

Every value below is a *provisional default* (`D32`): configurable, reversible, and confirmed before
implementation. Acceptance criteria refer to "the configured" value; the number in parentheses is
the default used by the ACs' verification.

| Knob | Default | Used by |
|---|---|---|
| Captive Session lifetime | 30 minutes | `AC-STORE-006` |
| Credential re-binds per Captive Session | 2 | `AC-STORE-008` |
| Top-up lifetime | 15 minutes | `AC-WALLET-008` |
| Minimum / maximum top-up | Rp5.000 / Rp2.000.000 | `AC-WALLET-009` |
| Customer-Service adjustment cap | Rp250.000 | `AC-WALLET-011` |
| Provisioning retry window | 24 hours | `AC-ORDER-012` |
| Provider hold | 7 × 24 hours | `AC-SETTLE-005` |
| Withdrawal threshold | Rp100.000 | `AC-SETTLE-005` |
| Minimum Provider margin | Rp0 | `AC-CATALOG-007` |
| Maximum Provider margin | Rp100.000 | `AC-CATALOG-007` |
| Portal status poll advice | every 3 seconds | `AC-ORDER-008` |

## Business Rules

### REQ-PROV-001: A Provider is approved before it can sell or be paid

A hotspot operator applies with a business identity, a bank account in the same name, an adapter
configuration, and at least one published Product; an Admin decides.

#### Acceptance criteria

- `AC-PROV-001`: Given an `active` Account without an application, when it applies, then a Provider
  is stored as `pending` and the response is `201 CREATED`; a second application by the same
  Account is rejected with `409 CONFLICT`.
- `AC-PROV-002`: Given a Provider that is not `approved`, when its Storefront is requested, then
  the response is `404 NOT_FOUND`, and no Order for its Products can be created.
- `AC-PROV-003`: Given a `pending` Provider, when an Admin approves it, then it becomes `approved`
  and the applicant's Role becomes `provider` bound to it.
- `AC-PROV-004`: Given an approval request whose bank account holder differs from the Provider legal
  name, when it is submitted, then the response is `400 INVALID_PAYLOAD` and the Provider stays
  `pending`.
- `AC-PROV-005`: Given a `pending` Provider, when an Admin rejects it with a reason, then it becomes
  `rejected`, the reason is recorded, and the applicant keeps Role `customer`.
- `AC-PROV-006`: Given a `pending` Provider, when it requests a withdrawal, then the response is
  `409 SETTLEMENT_BLOCKED`.

### REQ-PROV-002: Selling and settlement are separate switches

An Admin stops new sales without cutting off customers who already paid, and freezes settlement
without stopping earnings accrual.

#### Acceptance criteria

- `AC-PROV-007`: Given `sales_suspended` on an approved Provider, when an Order for one of its
  Products is submitted, then the response is `409 PRODUCT_UNAVAILABLE`, and its Storefront still
  lists Products marked as not purchasable.
- `AC-PROV-008`: Given `sales_suspended`, when an Order was accepted before the switch, then its
  Provisioning and its Provider Balance credit still proceed.
- `AC-PROV-009`: Given `settlement_frozen`, when a withdrawal is requested, then the response is
  `409 SETTLEMENT_BLOCKED`, while accepted Provisioning still credits the Provider Balance.
- `AC-PROV-010`: Given one switch set, when the other is read, then its value is unchanged.

### REQ-PROV-003: Provider authority never crosses its Provider

A `provider` Role acts only on the Provider it belongs to.

#### Acceptance criteria

- `AC-PROV-011`: Given access tokens of two Provider Users, when one addresses the other Provider's
  Product, Balance, or Order, then the response is `403 FORBIDDEN`.
- `AC-PROV-012`: Given an Account whose Role is `provider` and whose membership is missing or
  revoked, when it calls a Provider endpoint, then the response is `403 FORBIDDEN`.
- `AC-PROV-013`: Given a Provider User, when it approves its own Provider, changes a margin, or
  approves a withdrawal, then the response is `403 FORBIDDEN`.

### REQ-CATALOG-001: A Provider publishes Products with declared limits

A Product is not an open field: the Provider states the specifications and the router profile that
fulfils them, and cannot publish until both exist.

#### Acceptance criteria

- `AC-CATALOG-001`: Given a Provider User, when a Product is created without a name, a positive
  base price, at least one specification, or a `profile_ref`, then the response is
  `400 INVALID_PAYLOAD` and nothing is stored.
- `AC-CATALOG-002`: Given a `draft` Product, when it is published, then it appears in the Storefront
  only if the Provider is `approved`; otherwise the response is `403 FORBIDDEN`.
- `AC-CATALOG-003`: Given a published Product, when it is archived, then it disappears from the
  Storefront and Orders already accepted for it are unaffected.
- `AC-CATALOG-004`: Given an unknown Product identifier, when checkout is attempted, then the
  response is `404 NOT_FOUND`.

### REQ-CATALOG-002: The dealer sets one visible price and snapshots it

The price the Storefront shows is the price the Wallet is charged, and later price changes never
rewrite an accepted Order.

#### Acceptance criteria

- `AC-CATALOG-005`: Given a Provider with a margin default and a Product with no override, when the
  Product is read, then `final_price` equals `base_price + provider_margin`.
- `AC-CATALOG-006`: Given a Product with a margin override, when it is read, then `final_price`
  equals `base_price + product_margin` and the default does not apply.
- `AC-CATALOG-007`: Given a margin outside the configured bounds (default `0`–`100000`), when it is
  set, then the response is `400 INVALID_PAYLOAD`.
- `AC-CATALOG-008`: Given an admin changes a margin or a Provider changes a base price, when an
  Order accepted earlier is read, then its `base_price`, `margin`, and `final_price` are unchanged.
- `AC-CATALOG-009`: Given an Order, when it is charged, then the debited amount equals the
  `final_price` shown for that Product at checkout time.
- `AC-CATALOG-010`: Given a `provider` Role, when it sets a margin on its own Product, then the
  response is `403 FORBIDDEN`.

### REQ-STORE-001: The Storefront is public and reveals nothing private

A Storefront answer needs no authentication and exposes only what a buyer must see.

#### Acceptance criteria

- `AC-STORE-001`: Given an approved Provider with published Products, when its Storefront is
  requested without a token, then `200 OK` lists each Product's name, specifications, and
  `final_price`.
- `AC-STORE-002`: Given a `pending` or `rejected` Provider, when its Storefront is requested, then
  the response is `404 NOT_FOUND`.
- `AC-STORE-003`: Given any Storefront response, when its body is inspected, then it contains no
  `base_price`, margin, bank detail, adapter configuration, or adapter secret.
- `AC-STORE-004`: Given `sales_suspended`, when the Storefront is requested, then Products are
  listed with `purchasable: false`.

### REQ-STORE-002: Captive Sessions are opaque and classify their runtime

The portal asks for a session before it knows who the customer is; the session, not the page,
decides what may happen next.

#### Acceptance criteria

- `AC-STORE-005`: Given a request without a token, when a Captive Session is created with a
  Provider key, then `201 CREATED` returns an opaque `session_id`, `portal_runtime`,
  `handoff_allowed`, and `expires_at`.
- `AC-STORE-006`: Given a User-Agent of the operating system's captive sheet, when the session is
  created, then `portal_runtime` is `captive_assistant` or `captive_login_app`, `handoff_allowed`
  is `false`, and the value is not taken from a request field.
- `AC-STORE-007`: Given a session older than its configured lifetime, when an Order is submitted
  with it, then the response is `410 CAPTIVE_SESSION_EXPIRED` and nothing is debited.
- `AC-STORE-008`: Given a session that already re-bound its client twice, when a third re-bind is
  submitted within the session lifetime, then the response is `409 CONFLICT`.
- `AC-STORE-009`: Given any unauthenticated response, when the body is inspected, then the captured
  `client_mac`, `client_ip`, and User-Agent are absent.

### REQ-STORE-003: Checkout runs in the portal, with or without the application

A customer standing in the walled garden can register, top up, and pay without leaving it or
installing anything.

#### Acceptance criteria

- `AC-STORE-010`: Given a Customer with a Wallet balance and no application installed, when the
  Order is submitted from the portal using an access token from the existing auth API, then the
  Order is created and paid.
- `AC-STORE-011`: Given a person with no Account, when Registration and OTP verification are
  completed through the existing auth endpoints from the portal, then the new Account can complete
  checkout without any other client.
- `AC-STORE-012`: Given checkout endpoints, when they are called with only their path identity and
  no cookie, then they behave identically to a call with stale cookies.

### REQ-WALLET-001: Every balance change is an entry, and money never persists in flight

Balance is derived from ledger entries; a debit that the balance cannot cover changes nothing.

#### Acceptance criteria

- `AC-WALLET-001`: Given a Wallet, when it is read, then the balance equals the sum of its entries
  and each entry names its kind and its referencing Order, Top-Up, or adjustment.
- `AC-WALLET-002`: Given a Wallet balance below a Product's `final_price`, when checkout is
  submitted, then the response is `402 INSUFFICIENT_BALANCE`, no Order exists, and the balance is
  unchanged.
- `AC-WALLET-003`: Given Account A, when it reads a Wallet by Account B's identifier, then the
  response is `404 NOT_FOUND`.
- `AC-WALLET-004`: Given concurrent debits that together exceed the balance, when they run on
  PostgreSQL, then exactly the affordable subset succeeds and the balance never goes negative.

### REQ-WALLET-002: Top-ups are confirmed by the gateway, once

A Top-Up becomes money only through a verified gateway callback, and a callback is never counted
twice.

#### Acceptance criteria

- `AC-WALLET-005`: Given an authenticated Customer, when a Top-Up is requested with an amount in
  bounds, then `201 CREATED` returns a reference, the amount, a locally renderable QR string, and
  `expires_at`; no redirect URL is returned.
- `AC-WALLET-006`: Given a callback whose signature does not verify, when it is submitted, then the
  response is `401 UNAUTHORIZED` and no Wallet changes.
- `AC-WALLET-007`: Given a valid callback for an unmatched reference, when it is submitted, then the
  response is `404 NOT_FOUND` and no Wallet changes.
- `AC-WALLET-008`: Given a callback already credited for that reference, when it is submitted
  again, then the response is `200 OK` and the Wallet is credited no further.
- `AC-WALLET-009`: Given a callback whose paid amount differs from the requested amount, when it is
  submitted, then the response is `422 UNPROCESSABLE_ENTITY` and no Wallet changes.
- `AC-WALLET-010`: Given an unpaid Top-Up past `expires_at`, when a callback arrives, then the
  response is `409 CONFLICT` and no Wallet changes.
- `AC-WALLET-011`: Given an amount below the configured minimum or above the configured maximum,
  when a Top-Up is requested, then the response is `400 INVALID_PAYLOAD`.

### REQ-WALLET-003: Customer Service may correct money only within a limit

Refunds and adjustments are attributed to the operator who made them.

#### Acceptance criteria

- `AC-WALLET-012`: Given a Customer Service user, when a manual Top-Up is recorded, then the Wallet
  is credited once and the entry records the operator's Account id.
- `AC-WALLET-013`: Given an adjustment above the configured cap (default `250000`), when a Customer
  Service user submits it, then the response is `403 FORBIDDEN`; an Admin may submit the same
  adjustment.
- `AC-WALLET-014`: Given any customer-facing Wallet response, when its body or the response log is
  inspected, then no bank account, credential, or operator note is present.

### REQ-ORDER-001: An Order is created and paid together

Either the Order exists and the Wallet is debited, or neither happens.

#### Acceptance criteria

- `AC-ORDER-001`: Given a sufficient balance and a purchasable Product, when checkout is submitted,
  then one Order is stored as `paid`, one Wallet debit exists for its `final_price`, and the
  response is `201 CREATED`.
- `AC-ORDER-002`: Given a request without a valid access token, when checkout is submitted, then
  the response is `401 UNAUTHORIZED` and nothing is debited.
- `AC-ORDER-003`: Given the same idempotency key submitted twice, when the second request arrives,
  then the same Order is returned with `200 OK`, and the Wallet is debited once.
- `AC-ORDER-004`: Given the same idempotency key with a different Product or captive session, when
  the second request arrives, then the response is `409 IDEMPOTENCY_CONFLICT` and nothing is
  debited.
- `AC-ORDER-005`: Given two simultaneous requests with one idempotency key, when they run on
  PostgreSQL, then exactly one Order exists and exactly one debit exists.

### REQ-ORDER-002: Provisioning is attempted synchronously or pulled, and retried safely

A Provider may answer immediately or fetch later; neither path may produce a second credential.

#### Acceptance criteria

- `AC-ORDER-006`: Given an accepted Order, when Provisioning is attempted, then exactly one
  credential exists for it before any dispatch, and its password is stored encrypted.
- `AC-ORDER-007`: Given a Provider on the gRPC adapter, when it accepts, then the Order is `active`
  in the checkout response and no retry is scheduled.
- `AC-ORDER-008`: Given a Provider on the pull adapter, when the Order is accepted, then it is
  `provisioning`, and the portal's status read reports `provisioning` until an acknowledgement
  arrives; the page is told to poll, and no error is reported while the retry window is open.
- `AC-ORDER-009`: Given a retried Provisioning, when it is dispatched again, then the username and
  password are the ones already stored, and the number of distinct credentials for the Order stays
  one.
- `AC-ORDER-010`: Given a Provider that definitively rejects (unknown profile, deactivated Product,
  blocked Provider), when the answer arrives, then the Order is `rejected`, the Wallet is refunded
  in full once, and no Provider Balance entry exists.
- `AC-ORDER-011`: Given a Provider that is unreachable or times out, when the attempt fails, then
  the Order stays `provisioning` and is retried; the Wallet is never refunded by the system.
- `AC-ORDER-012`: Given retries exhausted over the configured window (default 24 hours), when the
  last attempt fails, then the Order becomes `manual_review` and remains unrefunded until a Customer
  Service decision.
- `AC-ORDER-013`: Given a `paid` Order not yet dispatched, when the Customer cancels it, then the
  Wallet is refunded in full and the Order is `cancelled`.
- `AC-ORDER-014`: Given an Order already dispatched to the Provider, when the Customer cancels it,
  then the response is `409 CONFLICT` and nothing changes.

### REQ-ORDER-003: A credential belongs to one session and one device

Only the session that paid sees the credential, and the credential only works from the device that
opened that session.

#### Acceptance criteria

- `AC-ORDER-015`: Given an Order in `active`, when its owning Captive Session reads its status, then
  the username and password are returned; another session reading the same Order receives
  `404 NOT_FOUND`.
- `AC-ORDER-016`: Given an Order whose session re-binds to a new MAC, when Provisioning is updated,
  then the same credential is upserted with the new MAC and the previous binding is not reusable.
- `AC-ORDER-017`: Given an Order that is not `active`, when a status read occurs, then no password is
  returned.
- `AC-ORDER-018`: Given an Order whose Product active period has elapsed, when it is read, then its
  status is `expired` and no credential is returned, while nothing is revoked on the router by this
  system.

### REQ-ORDER-004: Every step of an Order is explainable

Support must answer "where did my money and my internet go" without guessing.

#### Acceptance criteria

- `AC-ORDER-019`: Given an Order, when its owner or Customer Service reads it, then the timeline
  lists every state change with its timestamp and the Provider adapter's last answer, and no
  password or access token.
- `AC-ORDER-020`: Given any Order, Wallet, or Provisioning log line, when the log is inspected, then
  no credential password and no Provider adapter secret is present.

### REQ-SETTLE-001: A Provider earns when its credential is accepted

Earnings follow accepted Provisioning, and a refund either reverses or never creates an entry.

#### Acceptance criteria

- `AC-SETTLE-001`: Given an accepted Provisioning, when the Provider Balance is read, then it is
  credited with the Order's `base_price`, not the `final_price`.
- `AC-SETTLE-002`: Given a paid Order still in `provisioning`, when the Provider Balance is read,
  then no entry exists for it, and it appears as a pending amount instead.
- `AC-SETTLE-003`: Given a rejected Order, when the Provider Balance is read, then no entry exists
  for it.
- `AC-SETTLE-004`: Given a credited Order refunded by Customer Service, when the Provider Balance is
  read, then a reversal entry of the same amount exists and the balance may be negative.

### REQ-SETTLE-002: Withdrawals respect the hold, the threshold, and an Admin

A Provider can take out only money that is old enough and only with approval.

#### Acceptance criteria

- `AC-SETTLE-005`: Given a available provider earnings above the threshold and older than the hold,
  when a withdrawal is requested, then the response is `201 CREATED` with status `requested`.
- `AC-SETTLE-006`: Given earnings newer than the hold, or a total below the threshold, when a
  withdrawal is requested, then the response is `409 SETTLEMENT_BLOCKED` and nothing is reserved.
- `AC-SETTLE-007`: Given a negative Provider Balance, when a withdrawal is requested, then the
  response is `409 SETTLEMENT_BLOCKED`.
- `AC-SETTLE-008`: Given a `requested` withdrawal, when a Provider User approves or rejects it, then
  the response is `403 FORBIDDEN`.
- `AC-SETTLE-009`: Given a `requested` withdrawal, when an Admin approves it, then it becomes
  `approved` and records the approving Account id; when an Admin rejects it, the reserved amount
  returns to available earnings.
- `AC-SETTLE-010`: Given two simultaneous withdrawal requests that together exceed available
  earnings, when they run on PostgreSQL, then exactly one is accepted.
- `AC-SETTLE-011`: Given a claimed withdrawal already counted against the balance, when the Provider
  reads its balance, then the claimed amount is not part of available earnings.

## Contract Commitments

| Requirement | Observable commitment | Contract operation |
|---|---|---|
| `REQ-PROV-001` | Application `201`, second `409`, approval grants the Role, mismatched bank `400` | `API-PROV-001`, `API-PROV-002`, `API-PROV-003` |
| `REQ-PROV-002` | Two independent switches; suspended sales still provision and still earn | `API-PROV-004`, `API-PROV-005` |
| `REQ-PROV-003` | Cross-Provider access `403`; self-approval `403` | `API-PROV-001`–`API-PROV-005`, `API-SETTLE-004` |
| `REQ-CATALOG-001` | Incomplete Product `400`; publish needs approval; archive hides | `API-CATALOG-001`, `API-CATALOG-002`, `API-CATALOG-003` |
| `REQ-CATALOG-002` | One visible price; margin bounds; immutable snapshot | `API-CATALOG-001`–`API-CATALOG-004`, `API-STORE-001`, `API-ORDER-001` |
| `REQ-STORE-001` | Public Storefront with `final_price` and no private fields | `API-STORE-001` |
| `REQ-STORE-002` | Opaque session, server-classified `portal_runtime`, expiry `410`, re-bind `409` | `API-STORE-002`, `API-STORE-003` |
| `REQ-STORE-003` | Checkout from the portal with an existing Account and no local storage | `API-ORDER-001`, `API-STORE-004` |
| `REQ-WALLET-001` | Derived balance, `402` on shortfall, no cross-account read | `API-WALLET-001` |
| `REQ-WALLET-002` | Locally rendered QR, signed by Tripay, credited once | `API-WALLET-002`, `API-WALLET-003`, `API-WALLET-004` |
| `REQ-WALLET-003` | Attributed manual credits, capped adjustments | `API-WALLET-005`, `API-WALLET-006` |
| `REQ-ORDER-001` | Atomic debit, idempotent retry, `409` on key reuse | `API-ORDER-001`, `API-ORDER-002` |
| `REQ-ORDER-002` | Sync `active`, pull `provisioning`, retry reuses credential, refund only on rejection | `API-ORDER-001`, `API-ORDER-002`, `API-PROV-006`, `API-PROV-007` |
| `REQ-ORDER-003` | Credential visible to its session only, rebindable twice | `API-STORE-003`, `API-STORE-004`, `API-PROV-007` |
| `REQ-ORDER-004` | Timeline for owner and support, no secrets in logs | `API-ORDER-004`, `API-CS-001` |
| `REQ-SETTLE-001` | Base price credited at acceptance; reversal on refund | `API-PROV-007`, `API-CS-002`, `API-SETTLE-001` |
| `REQ-SETTLE-002` | Hold, threshold, negative balance, Admin approval, available/claimed split | `API-SETTLE-001`–`API-SETTLE-004` |

## State and Operation Matrix

**Provider**

| Current state | Operation | Result | Allowed |
|---|---|---|---:|
| none | `POST /provider-applications` | `pending` | Yes |
| `pending` | admin approve | `approved`, Role granted | Yes |
| `pending` | admin reject | `rejected` | Yes |
| `pending` | withdraw | `409 SETTLEMENT_BLOCKED` | No |
| `approved` | `sales_suspended` on | no new Orders, active credentials live | Yes |
| `approved` | `settlement_frozen` on | no withdrawals, earnings accrue | Yes |
| `rejected` | Storefront read | `404 NOT_FOUND` | No |

**Product**

| Current state | Operation | Result | Allowed |
|---|---|---|---:|
| `draft` | publish (Provider approved) | `published` | Yes |
| `draft` | publish (Provider not approved) | `403 FORBIDDEN` | No |
| `published` | archive | `archived`, hidden from Storefront | Yes |
| `archived` | Storefront read | omitted | No |
| `archived` | checkout | `409 PRODUCT_UNAVAILABLE` | No |
| any | repeat the state already stored | unchanged, no write | Yes |
| any | write decided against a state another request already changed | nothing written, `409 CONFLICT` | No |

**Captive Session**

| Current state | Operation | Result | Allowed |
|---|---|---|---:|
| none | create | `201`, `expires_at` | Yes |
| live | create Order | Order bound to session | Yes |
| live | re-bind (1st, 2nd) | MAC updated on the credential | Yes |
| live | re-bind (3rd) | `409 CONFLICT` | No |
| expired | create Order | `410 CAPTIVE_SESSION_EXPIRED` | No |

**Order**

| Current state | Operation | Result | Next state | Allowed |
|---|---|---|---|---:|
| — | checkout (sufficient balance, purchasable) | `201`, Wallet debited | `paid` | Yes |
| — | checkout (insufficient balance) | `402 INSUFFICIENT_BALANCE` | — | No |
| `paid` | gRPC accept | `200`, credential ready | `active` | Yes |
| `paid` | dispatch to pull Provider | `202`, poll advised | `provisioning` | Yes |
| `paid` | customer cancel | refund | `cancelled` | Yes |
| `provisioning` | acknowledgement | ready | `active` | Yes |
| `provisioning` | definitive rejection | refund | `rejected` | Yes |
| `provisioning` | retry window exhausted | no refund | `manual_review` | Yes |
| `provisioning` | customer cancel | `409 CONFLICT` | `provisioning` | No |
| `manual_review` | CS refund | refund | `rejected` | Yes |
| `active` | active period elapses | informational | `expired` | Yes |
| `expired` | status read | no credential | `expired` | No |

**Top-Up and Withdrawal**

| Current state | Operation | Result | Next state |
|---|---|---|---|
| — | top-up requested | `201`, QR, `expires_at` | `pending` |
| `pending` | signed callback, amount matches | credit once | `paid` |
| `pending` | expired, then callback | `409 CONFLICT` | `expired` |
| `pending` | duplicate callback | `200`, no second credit | `paid` |
| — | withdrawal requested (hold, threshold, balance) | `201` | `requested` |
| `requested` | Admin approves | `approved` | `approved` |
| `requested` | Admin rejects | amount released | `rejected` |

## Failure Cases

| Condition | Expected behavior | Result code |
|---|---|---|
| Missing/invalid access token on checkout, Wallet, or Provider route | Rejected before the handler | `401 UNAUTHORIZED` |
| Body validation (missing Product, amount out of bounds, margin out of bounds) | Rejected before the service is called | `400 INVALID_PAYLOAD` |
| Account addresses another Account's Wallet or Order | Not found, never enumerated | `404 NOT_FOUND` |
| Role not permitted (Provider acting as Admin or on another Provider) | No state change | `403 FORBIDDEN` |
| A Provider sends the Admin-owned margin on a Product write | No state change | `403 FORBIDDEN` |
| A Product write is decided against a state another request already changed | Nothing written | `409 CONFLICT` |
| Wallet cannot cover the price | No Order, no debit | `402 INSUFFICIENT_BALANCE` |
| Captive Session expired | No Order, no debit | `410 CAPTIVE_SESSION_EXPIRED` |
| Provider not approved, Product archived, sales suspended | No Order, no debit | `409 PRODUCT_UNAVAILABLE` |
| Reused idempotency key with a different Order intent | No second Order | `409 IDEMPOTENCY_CONFLICT` |
| Provider definitively rejects Provisioning | Order refunded once | `422 PROVISIONING_REJECTED` |
| Provider unreachable or slow | Retried, no refund | `502 PROVIDER_UNAVAILABLE` on the adapter call only |
| Retry window exhausted | `manual_review`, unrefunded | `200` status read with `manual_review` |
| Gateway callback fails signature check | No credit | `401 UNAUTHORIZED` |
| Gateway callback for another amount or an expired Top-Up | No credit | `422 UNPROCESSABLE_ENTITY` / `409 CONFLICT` |
| Withdrawal blocked by hold, threshold, freeze, or negative balance | Nothing reserved | `409 SETTLEMENT_BLOCKED` |

## Authorization

- Public: `GET /storefront/{provider_key}`, `POST /captive-sessions`, `GET /captive-sessions/{id}`,
  and `POST /payments/tripay/callback` (authenticated by signature, not by token).
- Authenticated Customer: ordering, cancelling, reading own Orders, own Wallet, creating Top-Ups.
- `provider` Role, bound to one Provider: own Products, own Storefront preview, own Orders' delivery
  status, own Balance and withdrawals.
- `customer_service`: read Orders and Wallets across the platform, refund and adjust within the
  configured cap, record manual Top-Ups.
- `admin`: Provider approval and rejection, both switches, margins, Settlement approval, and every
  Customer Service action without the cap.
- Provider Users never act on another Provider; no Role acts on its own approval or settlement.
- Responses never carry credential passwords except to the owning Captive Session, and never carry
  adapter secrets, bank details to customers, or access tokens.

## Data Integrity and Concurrency

- Wallet balance is derived from ledger entries; a debit writes its entry in the same transaction
  that creates the Order, and a shortfall writes nothing.
- Order creation is guarded by a unique idempotency key per Account; a duplicate key returns the
  original Order.
- A Provider Balance entry is written in the same transaction that records an accepted Provisioning
  result; a definitive rejection writes none.
- Provisioning has exactly one credential row per Order; retries read it rather than generating.
- Withdrawal approval reserves entries; concurrent requests cannot reserve the same earnings
  (PostgreSQL row lock and partial unique index, proved by a `TEST_POSTGRES_DSN` test).
- Top-Up credit is guarded by a unique gateway reference, so a duplicated callback cannot credit
  twice.
- The two Provider switches are plain columns updated independently; changing one never writes the
  other.
- Captive Session re-bind increments a counter in the same transaction that updates the MAC, so the
  third attempt is rejected under concurrency.

## Non-Functional Constraints

- The Storefront and captive checkout surfaces must work without cookies, without `localStorage`,
  and without navigation to a third-party origin; the payment QR is rendered from data returned by
  this API (`AC-STORE-012`, `AC-WALLET-005`).
- All money is IDR with no minor unit; all timestamps are RFC 3339 UTC; all identifiers in
  responses are opaque strings for Captive Sessions and numeric for Accounts, Products, and Orders.
- Provider adapter calls carry a bounded timeout; no HTTP request blocks on an adapter for longer
  than the configured provisioning timeout.

## Accessibility

Not applicable to this backend feature; the portal pages are covered by the hotspot template
contract, not by this spec.

## Scenarios

### SC-001: A walk-in customer buys without installing anything

**Given** a person with no Account connects to Provider `kopi-net`'s hotspot
**When** they read the Storefront, register with phone and OTP, top up with a locally rendered QR,
and submit checkout
**Then** one Order is `paid`, the Wallet is debited by the displayed `final_price`, their phone
stays on the captive page, and — once Provisioning is acknowledged — the page logs them in without
typing a credential.

### SC-002: The Provider's router is offline during payment

**Given** a pull-adapter Provider whose router is unreachable
**When** an Order is paid
**Then** the Order is `provisioning` and the Wallet stays debited, the page shows progress rather
than an error, and when the router polls again the same credential is applied and the page logs in.

### SC-003: The Provider definitively rejects the Product

**Given** a Provider whose `profile_ref` no longer exists at its router
**When** Provisioning is answered with a rejection
**Then** the Order is `rejected`, the Wallet is refunded once, the Provider Balance gets no entry,
and the page tells the customer their balance is restored.

### SC-004: A rotated Wi-Fi address

**Given** a Customer's Order `active` on iOS with a private Wi-Fi address that changes
**When** the page re-binds the session to the new address twice and then a third time
**Then** the first two re-binds upsert the same credential and the third is rejected with
`409 CONFLICT`.

### SC-005: Support corrects an Order ten minutes later

**Given** an `active` Order whose router never served the customer
**When** Customer Service refunds it
**Then** the Wallet is credited in full, a reversal entry appears in the Provider Balance, and the
Provider's available earnings drop while new earnings continue to accrue.

### SC-006: A Provider tries to pay itself

**Given** a Provider User and a `requested` withdrawal
**When** it calls the Admin approval route
**Then** the response is `403 FORBIDDEN`, nothing is approved, and the attempt is logged with the
caller's Account id.

## Blocking Open Questions

None. Every behaviour-affecting decision (`D01`–`D32`) was resolved by the product owner on
2026-12-23. The *provisional defaults* in the table above are values, not open behaviour: each is
configurable and each acceptance criterion is written against "the configured" value.

| ID | Question | Controls | Requested reference/example | Owner | Status | Resolution |
|---|---|---|---|---|---|---|
| — | None | — | — | — | Closed | — |

## Requirement Coverage

| Requirement | Acceptance criteria | Source |
|---|---|---|
| `REQ-PROV-001` | `AC-PROV-001`–`AC-PROV-006` | `D01`, `D25`, `D26`, `D30` |
| `REQ-PROV-002` | `AC-PROV-007`–`AC-PROV-010` | `D24` |
| `REQ-PROV-003` | `AC-PROV-011`–`AC-PROV-013` | `D25` |
| `REQ-CATALOG-001` | `AC-CATALOG-001`–`AC-CATALOG-004` | `D02`, `D14`, `D15` |
| `REQ-CATALOG-002` | `AC-CATALOG-005`–`AC-CATALOG-010` | `D12`, `D13` |
| `REQ-STORE-001` | `AC-STORE-001`–`AC-STORE-004` | `D03`, `D06`, `D14`, `D24` |
| `REQ-STORE-002` | `AC-STORE-005`–`AC-STORE-009` | `D07`, `D09`, `D11` |
| `REQ-STORE-003` | `AC-STORE-010`–`AC-STORE-012` | `D08`, `D10`, `D28`, `D29` |
| `REQ-WALLET-001` | `AC-WALLET-001`–`AC-WALLET-004` | `D05`, `D18` |
| `REQ-WALLET-002` | `AC-WALLET-005`–`AC-WALLET-011` | `D27`, `D29` |
| `REQ-WALLET-003` | `AC-WALLET-012`–`AC-WALLET-014` | `D25` |
| `REQ-ORDER-001` | `AC-ORDER-001`–`AC-ORDER-005` | `D18` |
| `REQ-ORDER-002` | `AC-ORDER-006`–`AC-ORDER-014` | `D15`, `D16`, `D17`, `D19`, `D20` |
| `REQ-ORDER-003` | `AC-ORDER-015`–`AC-ORDER-018` | `D07`, `D11` |
| `REQ-ORDER-004` | `AC-ORDER-019`, `AC-ORDER-020` | `D31` |
| `REQ-SETTLE-001` | `AC-SETTLE-001`–`AC-SETTLE-004` | `D21`, `D22` |
| `REQ-SETTLE-002` | `AC-SETTLE-005`–`AC-SETTLE-011` | `D23`, `D30` |

## Approval

- [x] Scope and exclusions are explicit.
- [x] Success and failure behavior are measurable.
- [x] Authorization is explicit.
- [x] State transitions and destructive effects are explicit.
- [x] Defaults, ordering, retry, and idempotency are explicit where applicable.
- [x] Data integrity and concurrency invariants are explicit.
- [x] Every requirement and acceptance criterion has stable IDs and source coverage.
- [x] API contract applicability is explicit; contract operations are linked.
- [x] Blocking Open Questions is `None`.
- **Approved by**: Product owner (grill session)
- **Approved at**: 2026-12-23
