# Design: Provider Marketplace and Captive Checkout

- **Jira feature**: Unassigned (package directory chosen by the product owner)
- **Requirements**: [requirements.md](requirements.md)
- **API contract**: [api-contract.md](api-contract.md) — Required
- **Requirements revision**: 2
- **Contract revision**: 19
- **Requirements status**: Approved
- **Contract status**: Approved
- **Design revision**: 11
- **Status**: Approved

## Architecture References

- **ADR index**: [docs/adr](../../adr/README.md)
- **Diagram index**: [docs/diagram](../../diagram/README.md)
- **ADRs**: [0002 — Context-carried transaction seam](../../adr/0002-context-carried-transaction-seam.md) (reused),
  [0003 — Serve captive checkout on the web](../../adr/0003-serve-captive-checkout-on-the-web.md),
  [0004 — Credit provider earnings at provisioning](../../adr/0004-credit-provider-earnings-at-provisioning.md),
  [0005 — Provision through a provider adapter port](../../adr/0005-provision-through-a-provider-adapter-port.md),
  [0006 — Model providers as an aggregate with membership](../../adr/0006-model-providers-as-an-aggregate-with-membership.md),
  [0008 — Report a write that matched nothing](../../adr/0008-report-a-write-that-matched-nothing.md),
  [0009 — Answer a cancel miss from the scoped row](../../adr/0009-answer-a-cancel-miss-from-the-scoped-row.md),
  [0010 — Reserve whole earnings](../../adr/0010-reserve-whole-earnings-and-pay-what-was-reserved.md)
- **Durable diagrams**: [0001 — Captive checkout to provisioning](../../diagram/0001-captive-checkout-to-provisioning.md),
  [0002 — Order and credential state model](../../diagram/0002-order-and-credential-state-model.md),
  [0003 — Marketplace funds model](../../diagram/0003-marketplace-funds-model.md)
- **Feature-local views**: [Dependency direction](#dependency-direction) and
  [Persistence](#persistence); flow, lifecycle, and funds live in the durable diagrams above

## Architecture Decision Scan

| Topic | Existing authority | Decision location | Action |
|---|---|---|---|
| Captive access handoff | None; the template posts a typed credential | [ADR 0003](../../adr/0003-serve-captive-checkout-on-the-web.md) | create |
| Money and provider earnings | `payment` is a stub with no balance and no ledger | [ADR 0004](../../adr/0004-credit-provider-earnings-at-provisioning.md) | create |
| Provider credential delivery | No RouterOS/RADIUS integration exists in the repository | [ADR 0005](../../adr/0005-provision-through-a-provider-adapter-port.md) | create |
| Provider identity and roles | `Role` carries `customer`/`admin` only ([ADR 0001](../../adr/0001-phone-otp-auth-and-jwt-tokens.md)) | [ADR 0006](../../adr/0006-model-providers-as-an-aggregate-with-membership.md) | create |
| Multi-repository atomicity | Context-carried transaction seam | [ADR 0002](../../adr/0002-context-carried-transaction-seam.md) | reuse |
| Envelope and stable codes | `internal/pkg/response`, `internal/common/enum` | contract (five new codes) | extend |
| Field-level encryption | Deliberately absent today (`AGENTS.md`) | design (`internal/pkg/secretbox`) | create |
| Storefront delivery | Static template calls `backendBaseUrl` + `/packages` (unimplemented) | design (public `catalog`+`store` handlers) | replace the dangling contract |
| Dependency direction | `payment` → `user` service precedent (no cycles) | design (consumer-defined port below) | reuse pattern |
| Where a write's precondition lives, and how a missed write is reported | No rule; three Provider writes answered a zero-row result three ways | [ADR 0008](../../adr/0008-report-a-write-that-matched-nothing.md), [0009](../../adr/0009-answer-a-cancel-miss-from-the-scoped-row.md) | create |
| Cross-aggregate margin ownership | `providers.margin` is the Provider's column, the pricing rule is `catalog`'s | [ADR 0007](../../adr/0007-let-catalog-write-the-admin-margin.md) | reuse |

## Visual Architecture Check

| Trigger | Present? | Required view |
|---|---:|---|
| Domain/service boundary | Yes | [Diagram 0001](../../diagram/0001-captive-checkout-to-provisioning.md) context |
| Actor or external-system interaction | Yes | [Diagram 0001](../../diagram/0001-captive-checkout-to-provisioning.md) sequence (page, Tripay, provider router) |
| Multi-component request/event flow | Yes | [Diagram 0001](../../diagram/0001-captive-checkout-to-provisioning.md) |
| Lifecycle or state transition | Yes | [Diagram 0002](../../diagram/0002-order-and-credential-state-model.md) |
| Entity relationship | Yes | [Diagram 0003](../../diagram/0003-marketplace-funds-model.md) ERD + [Persistence](#persistence) |
| Concurrency, retry, or failure flow | Yes | [Diagram 0002](../../diagram/0002-order-and-credential-state-model.md) failure paths |
| Dependency direction or runtime topology | Yes | [Dependency direction](#dependency-direction) |

## Feature-Local Views

### Dependency direction

`order` orchestrates; every other domain is called downward. The one upward call — an adapter result
finalising an Order — crosses a **consumer-defined port** so no package imports `order` back.

```mermaid
flowchart TD
  API["HTTP handlers (public + protected)"] --> Order["order.service"]
  Order --> Wallet["wallet.service"]
  Order --> Catalog["catalog.service"]
  Order --> Provider["provider.service"]
  Order --> Provisioning["provisioning.service"]
  Order --> Settlement["settlement.service"]
  Provisioning --> Sink["provisioning.ResultSink (interface)"]
  Sink -.->|"implemented by"| Order
  Settlement --> Wallet
  Catalog --> Provider
  Store["store.service (captive sessions)"] --> Provider
  Store --> Catalog
  Store --> OrderPort["store.OrderGateway (consumer port)"]
  OrderPort -.->|"implemented by"| Order
  Settlement --> PendingPort["settlement.PendingGateway (consumer port)"]
  PendingPort -.->|"implemented by"| Order
  Settlement --> Provider
```

Rules this view enforces:

- `provider`, `catalog`, `wallet`, `settlement`, `store`, and `provisioning` never import `order`.
- `order.service` is the only writer of `orders`, `order_events`, and the Wallet debit for checkout.
- The acknowledgement handler in `provisioning` depends on `ResultSink`, registered by `order` in
  `providers.go`; `wallet` and `provider` are leaves. `settlement` reads the pending figure
  through a port `order.Module` implements, answers the withdrawable gate from the Provider
  aggregate (reading the Provider repository, because the Provider service embeds settlement's
  balance read and depending on it would form a constructor cycle), and fills
  `provider.BalanceGateway`, so `provider` imports no `settlement` and `settlement` imports no
  `order`; `order` imports `settlement` only for the `PendingGateway` interface its adapter
  satisfies (the `Order --> Settlement` edge above).
- `store` reads the Order and asks for the credential binding through its own `OrderGateway`, which
  `order.Module` implements: `store` never imports `order`, and the credential-visible-while-active
  rule stays beside the Order status.

## Repository Alignment

- **Domains** follow the `internal/application/user/` anatomy: `entity`, `dto`, `repository`,
  `service`, `handler`, `module.go`, each with `*_test.go`:
  `provider`, `catalog`, `wallet`, `order`, `provisioning`, `settlement`, plus `store` for the two
  public captive-session handlers (it owns `captive_sessions` and no business aggregate beyond it).
- **Composition**: one `Module` per domain, all added to `internal/server/api/providers.go`.
  `order.Module` provides the `provisioning.ResultSink` implementation.
- **Routing**: `server/api/module.go` mounts authenticated groups as today; `catalog` and `store`
  register their `Storefront`/`CaptiveSession` routes on the **public** `apiV1` group, mirroring how
  `auth` mounts its credential routes there.
- **Envelope**: handlers call `response.Send`/`response.Render` only; services return
  `*response.AppError` constructors.
- **New codes**: `INSUFFICIENT_BALANCE`, `CAPTIVE_SESSION_EXPIRED`, `PRODUCT_UNAVAILABLE`,
  `PROVISIONING_REJECTED`, `SETTLEMENT_BLOCKED` join `internal/common/enum/result_code.enum.go`
  with the HTTP statuses in the contract.
- **Transactions**: services that span repositories take `db.Transactor` and wrap the writes
  (ADR 0002); repositories keep `params.Params` and `WithContext(ctx)`.
- **Config**: one `config.MarketplaceConfig` (`marketplace.*`) for the provisional defaults, the
  Tripay keys, and `credential_key`; no `os.Getenv`.
- **Migrations**: the foundation ticket (`T-011`) adds no tables; each domain ticket registers its
  entities in `internal/server/migration` (`entities()`, `ListTableEntity()`) and adds its own
  Atlas migration via `make migrate-diff`, so a migration lands with the domain that owns it.
- **Secret storage**: a new `internal/pkg/secretbox` (AES-256-GCM, key from
  `marketplace.credential_key`, boot fails in production when absent) — the repository's first
  field-level encryption, because a credential must be resendable on retry.
- **Hotspot template**: `KOPINETGO-2024/config/data/voucher.js` gains `providerKey` and a
  `storefrontPath` holding `/storefront/<providerKey>`; the dangling `packagesPath`/`activePeriodPath`
  contract is not implemented and is not adopted by this feature.

## Proposed Design

### Domain Model

| Domain | Aggregate root | Owns | Notes |
|---|---|---|---|
| `provider` | `Provider` | identity, bank, adapter config, switches, margin default, `pending`→`approved`/`rejected` | `ProviderMember` links an Account to one Provider ([ADR 0006](../../adr/0006-model-providers-as-an-aggregate-with-membership.md)) |
| `catalog` | `Product` | name, specifications, `profile_ref`, base price, margin override, `draft`→`published`→`archived` | reads the Provider margin; never stores a copy |
| `wallet` | `LedgerAccount` | entries for customers and Providers, `TopUp`, gateway callback handling, adjustments | one ledger table, two owner kinds ([ADR 0004](../../adr/0004-credit-provider-earnings-at-provisioning.md)) |
| `store` | `CaptiveSession` | portal runtime, reported client address, re-bind budget, expiry | owns no Order; reads it through `order` |
| `order` | `Order` | price snapshot, status, timeline, refund orchestration | the only order writer; implements `provisioning.ResultSink` |
| `provisioning` | `Credential` | username, encrypted password, bound MAC, attempts, adapter dispatch | the only holder of a credential ([ADR 0005](../../adr/0005-provision-through-a-provider-adapter-port.md)) |
| `settlement` | `Withdrawal` | reservation of earnings, decisions | reads `wallet` entries; writes no balance |

**Price rule.** `final_price = base_price + (margin_override ?? provider.margin)`. The computation
lives in `catalog.service`; `order.service` calls it once and stores the three numbers.

**Role rule.** `Principal.Role` stays a string claim. `provider` resolves its Provider through
`provider_members`; a missing membership is a `403` before the service runs
(`middleware.ProviderScope`). `admin` and `customer_service` are checked per route group.

### Application Operations

| Service method | Called by | Cross-domain work |
|---|---|---|
| `provider.Apply`, `Decide`, `SetSwitches`, `Me` | provider/admin handlers | none |
| `catalog.Create`, `Update`, `Storefront`, `SetProviderMargin`, `SetProductMargin`, `Price` | provider/admin/public handlers; `Price` is called by `order.Checkout` | reads `provider` for approval and margin; `Price` returns the `PriceQuote` — the `PriceSnapshot` an Order stores beside the live facts checkout gates and renders on — so the rule is not duplicated |
| `store.OpenSession`, `SessionStatus`, `Rebind` | public handlers | reads `provider`, `catalog`, and (for status) the Order + credential view owned by `order` |
| `wallet.RequestTopUp`, `HandleCallback`, `Get`, `ManualTopUp`, `Adjust` | wallet, CS, and callback handlers | callback verifies the signature in `pkg/tripay`, then one transaction |
| `order.Checkout`, `Cancel`, `Get`, `List`, `Refund` | order and CS handlers | one transaction over `wallet` debit + `order` + timeline; `provisioning.Prepare` and `Dispatch` then run outside it |
| `provisioning.Prepare`, `Dispatch`, `Acknowledge`, `PullScript` | `order` and provider handlers | `Acknowledge` calls `ResultSink`, which credits `wallet` and settles the Order |
| `settlement.RequestWithdrawal`, `Decide`, `Balance` | provider/admin handlers | locks and reserves `wallet` entries; reads the pending total from `order` through its port |

**Checkout ordering** (`order.Checkout`), matching [Diagram 0001](../../diagram/0001-captive-checkout-to-provisioning.md):

1. Validate the idempotency key; a replay returns the stored Order.
2. Resolve the Product, its Provider, and the effective margin; reject unapproved Provider, archived
   Product, or `sales_suspended` with `PRODUCT_UNAVAILABLE`.
3. Resolve the Captive Session; reject when expired or owned by another Provider.
4. **Inside one transaction**: insert the Order with its snapshot (the debit entry names its id),
   then debit the Wallet — the wallet move locks the ledger owner, re-reads the balance, and refuses
   a shortfall — and append the first timeline row. Checkout commits the Order, the debit, and the
   timeline only; the credential is provisioning's row.
5. **Outside the transaction**: `provisioning.Prepare` writes the one credential (username, sealed
   password, Product `profile_ref`, the Captive Session's MAC), then `provisioning.Dispatch` attempts
   delivery. A gRPC accept returns `active`; a pull Provider returns `provisioning`; an adapter error
   leaves `provisioning` and schedules a retry.

**Cancellation** (`order.Cancel`), before dispatch only:

1. Read the Order scoped to the calling Account; an Order already in `cancelled` is a `200` that refunded
   nothing, and any status past `paid` is `409` (AC-ORDER-014).
2. **Inside one transaction**: move `paid` to `cancelled` with the read status as the precondition,
   write the positive refund entry for the amount the Order's checkout entry debited (the Wallet
   owns the amount, not the caller), and append the timeline row.
3. A conditional move that matched nothing is answered from the row: if another cancel reached the
   target first, its refund and timeline row are the answer and this call reports `refunded: false`;
   if the Order moved past `paid`, the answer is `409` (`AC-ORDER-014`). The row supplies the status,
   the prices, and the timeline; the Product and Provider names are read at read time as
   `API-ORDER-001`'s `Order` schema requires, so that catalog read is the one the answer still
   depends on.

### Tripay gateway contract

`internal/pkg/tripay` owns the merchant-gateway transport; the wallet service owns what a paid
callback means for the ledger. The vendor facts below were checked against Tripay's public
documentation at `https://tripay.co.id/developer` on 2026-12-29, and the tests pin them against a
local `httptest` server rather than the live gateway.

- **Create a closed transaction**: `POST <tripay_base_url>/api/transaction/create` with
  `Authorization: Bearer <tripay_api_key>`, `Content-Type: application/json`, and
  `X-Tripay-Signature` = hex HMAC-SHA256 of `merchant_code + merchant_ref + amount` keyed with
  `tripay_private_key`.
- **Create body**: `method: "QRIS"`, `merchant_ref` (the Top-Up reference), `amount` (integer IDR),
  the required `customer_name`, `customer_email`, and `customer_phone` read from the Account profile
  (synthesised defaults when the Account has no name or email), one `order_items` entry carrying the
  reference and amount, `callback_url` when `marketplace.tripay_callback_url` is configured, and
  `expired_time` as the **Unix timestamp** of the Top-Up's `expires_at` — Tripay documents this field
  as a Unix timestamp, not minutes from now.
- **Create response**: `success`, `message`, and `data.{reference, merchant_ref, qr_string, amount,
  status}`. A non-2xx answer, `success: false`, or an empty `reference`/`qr_string` is a gateway
  failure that answers `502 PROVIDER_UNAVAILABLE` without storing a Top-Up row. The page renders
  `qr_string` locally; no redirect URL is used.
- **Callback**: `X-Callback-Signature` = hex HMAC-SHA256 over the raw body keyed with
  `tripay_private_key`, and `X-Callback-Event: payment_status`. Only `PAID` credits; a non-paid
  `payment_status` body may omit `paid_at`. The signature is verified before parsing, and the raw
  body is stored for dispute resolution.

### Persistence

Tables (all with `created_at`/`updated_at`, except `provider_members` and `withdrawal_claims`,
which record only `created_at` because a row is never edited; soft delete only where history is
required):

| Table | Key columns and constraints |
|---|---|
| `providers` | `key` unique; `status`; `owner_user_id`; bank fields; `adapter_kind`; `adapter_endpoint`; `adapter_cert_fingerprint`; `provisioning_token_hash` unique; `margin`; `sales_suspended`; `settlement_frozen`; `rejection_reason` |
| `provider_members` | `provider_id`, `user_id` unique together; `user_id` unique alone (one Provider per person) |
| `products` | `provider_id`; `status`; `specifications` jsonb; `profile_ref`; `base_price`; `margin_override` nullable |
| `captive_sessions` | opaque id (`ulid`); `provider_id`; `portal_runtime`; `user_agent`; `client_mac`; `client_ip`; `rebinds`; `expires_at` |
| `ledger_entries` | `owner_type` (`account`/`provider`), `owner_id`, `kind`, `amount`, `currency`, `reference_type`, `reference_id`, `available_at`, `actor_id`, `memo`; unique `(owner_type, owner_id, reference_type, reference_id, kind)` for idempotent money |
| `topups` | `reference` unique; `account_id` with `idempotency_key` unique; `amount`; `status`; `qr_string`; `expires_at`; `paid_at`; `gateway_reference` unique nullable; `raw_payload` jsonb |
| `adjustments` | `account_id`; `amount`; `reason`; `actor_id` — the attributed correction aggregate an adjustment entry points at |
| `orders` | `account_id`; `provider_id`; `product_id`; `captive_session_id`; `base_price`; `margin`; `final_price`; `status`; `idempotency_key`; unique `(account_id, idempotency_key)`; `failure_kind` (added by `T-008` with the rejection path that writes it) |
| `order_events` | `order_id`; `status`; `note`; `at` |
| `credentials` | `order_id` unique; `username` unique; `password_ciphertext`; `provider_id`; `profile_ref`; `bound_mac`; `acknowledged_at` (either Provider answer); `closed_at` (canceled before an answer); `exhausted_at`; `attempts`; `last_error`; `next_attempt_at` |
| `withdrawals` | `provider_id`; `amount`; `status`; `requested_by`; `decided_by`; `decided_at`; `idempotency_key` unique per Provider |
| `withdrawal_claims` | `withdrawal_id`; `ledger_entry_id` unique (an entry is claimed by at most one withdrawal) |

The table is the feature's target state, not the slice one branch ships: `T-005` creates `topups`
and `adjustments`, `T-007` creates `orders` (without `failure_kind`) and `order_events`, `T-008` adds
`credentials` and the rejection path's `failure_kind`, and `T-009` adds `withdrawals` and
`withdrawal_claims`. A manual Top-Up lives in `topups` with `reference` holding `evidence_ref` and
`idempotency_key` holding `"evidence:" + evidence_ref`, so the unique reference makes the credit one
per evidence reference; an adjustment ledger entry names its `adjustments` row as `reference_id`, so
the unique ledger index has a real source row per correction.

**Order display names are read, not snapshotted.** The Order stores its three prices and the ids of
the Product and Provider; the names a body renders are read from the aggregates when it is rendered.
Renaming a Product or Provider therefore changes what a past Order displays, which the contract states
as part of the `Order` schema. Copying the names onto the Order is additive — two columns and a
backfill — so this is a two-way door, and a client that needs the historical name keeps its own record.

Derived values, never stored: Wallet balance, `ProviderBalance.{pending, held, available, claimed}`.
`available` is the sum of unclaimed `earning` entries with `available_at <= now` and their
`reversal` counterparts; `held` is the same sum for earnings still inside the hold; `claimed` is the
net of earnings a live withdrawal reserved; `pending` is the base price of the Provider's Orders that
are `paid`, `provisioning`, or `manual_review`, read through the order port. A negative balance is
representable and blocks withdrawals.

A withdrawal reserves whole earnings, oldest first, and succeeds only when their total equals the
requested amount and meets the threshold; otherwise nothing is reserved. The scan skips an earning
it cannot fit and continues, so a later smaller earning can still complete the total. The stored
amount is therefore the requested amount and the paid amount
([ADR 0010](../../adr/0010-reserve-whole-earnings-and-pay-what-was-reserved.md)). A repeated
idempotency key is answered from the stored row before the policy runs, so a freeze or a changed
balance after the request does not change its answer.
`API-SETTLE-002` requires an idempotency key: the same key and amount answers `200` with the stored
withdrawal, and the same key with another amount is `409 IDEMPOTENCY_CONFLICT`.

### Contract Implementation Map

| Operation | Handler | Service | Repository |
|---|---|---|---|
| `API-PROV-001`–`API-PROV-005` | `provider.handler` | `provider.service` | `provider.repo` |
| `API-PROV-006`, `API-PROV-007` | `provisioning.handler` (public group) | `provisioning.service` | `provisioning.repo` |
| `API-CATALOG-001`–`API-CATALOG-004` | `catalog.handler` | `catalog.service` | `catalog.repo`, `provider.repo` |
| `API-STORE-001` | `catalog.handler` (public) | `catalog.service.Storefront` | `catalog.repo`, `provider.repo` |
| `API-STORE-002`–`API-STORE-004` | `store.handler` (public) | `store.service` | `store.repo` |
| `API-ORDER-001`–`API-ORDER-004` | `order.handler` | `order.service` | `order.repo`, `wallet.repo`, `provisioning.repo` |
| `API-WALLET-001`–`API-WALLET-003` | `wallet.handler` | `wallet.service` | `wallet.repo` |
| `API-WALLET-004` | `wallet.handler` (public) | `wallet.service.HandleCallback` | `wallet.repo` |
| `API-WALLET-005`, `API-WALLET-006` | `wallet.handler` (CS group) | `wallet.service` | `wallet.repo` |
| `API-CS-001`, `API-CS-002` | `order.handler` (CS group) | `order.service` | `order.repo`, `wallet.repo` |
| `API-SETTLE-001`–`API-SETTLE-004` | `settlement.handler` | `settlement.service` | `settlement.repo`, `wallet.repo` |

### Failure Handling

- **Wallet shortfall** (`AC-WALLET-002`): rejected before any write; no Order row exists afterwards.
- **Adapter unavailable** (`AC-ORDER-011`): recorded on the credential row and the timeline, Order
  stays `provisioning`, retry scheduled with backoff; the response is still `201` with the current
  status, never `5xx`. A transport failure and an unrecognized answer both take this path, because
  only a definitive rejection may refund.
- **Provisioning failure after the payment commit**: checkout logs it and answers the stored Order,
  never a `5xx`. A process that dies between the commit and `Prepare` leaves a `paid` Order with no
  credential row and no retry candidate; support resolves it, and `T-008` records the gap.
- **Adapter definitive rejection** (`AC-ORDER-010`): one transaction sets `rejected`, writes the
  Wallet refund entry, and leaves the Provider ledger untouched. A rejection that arrives after the
  retry window already moved the Order to `manual_review` is `409 CONFLICT`: `API-PROV-007` refuses
  an Order that is not awaiting provisioning, and only a Customer Service decision moves money from
  that state.
- **Retry window exhausted** (`AC-ORDER-012`): `manual_review` and an alert log; no automatic money
  movement. The credential stays open so a late acknowledgement can still move the Order to `active`,
  matching [Diagram 0002](../../diagram/0002-order-and-credential-state-model.md).
- **Customer-Service refund** (`AC-SETTLE-004`): one transaction moves a refundable Order to
  `rejected`, credits the Wallet in full once, appends the Provider reversal when the Order was
  credited (possibly taking the Provider Balance negative), retires an open credential so no pull
  document serves it, and records the reason on the timeline and the operator on the ledger entries.
  A repeat answers `200` with `refunded: false`; `paid` and `cancelled` Orders answer `409`.
- **Active period elapsed** (`AC-ORDER-018`): the period is a Provider-declared specification (D02),
  and D14 makes the marketplace record that declaration without policing it, so no clock computes
  `active → expired`. A stored `expired` Order renders `expired` with no credential and nothing is
  revoked on the router; the deviation is recorded on `T-008`.
- **Tripay callback anomalies** (`AC-WALLET-006`–`AC-WALLET-010`): rejected before the wallet write,
  stored raw for dispute; a duplicate is a `200` no-op.
- **Acknowledged twice** (`AC-ORDER-009`): the credential unique key means the second acknowledgement
  finds `acknowledged_at` set and returns `already_acknowledged`, writing no second earning.
- **Unknown `portal_runtime`**: stored as `unknown`, `handoff_allowed=false`; the page renders web
  checkout only.

### Concurrency and Idempotency

- **Checkout** — `orders(account_id, idempotency_key)` is unique, so a duplicate key never inserts a
  second Order. The Wallet debit locks the owner's ledger rows (`SELECT … FOR UPDATE`) so two
  simultaneous checkouts cannot both pass the balance check. `T-013` owns both PostgreSQL proofs
  (`TestWallet_DebitConcurrentPostgres`, `TestCheckout_ConcurrentIdempotencyPostgres`) on
  `TEST_POSTGRES_DSN`; until then they are planned, not evidence, and row locks are invisible on
  SQLite.
- **Provisioning** — one credential per Order (`credentials.order_id` unique). Retries read it and
  re-dispatch the same username/password, so duplicate router users are impossible for a correct
  upsert-by-username adapter (`AC-ORDER-009`). The retry sweep runs every
  `marketplace.provisioning_retry_interval` (default 30 s, requirements D16's ceiling), backs off per
  attempt, and measures the window from the credential's UTC `created_at`.
- **Acknowledgement** — `acknowledged_at` is claimed with a conditional update
  (`WHERE acknowledged_at IS NULL`) for either Provider answer; the loser sees
  `already_acknowledged`, and the earning entry's unique
  `(owner_type, owner_id, reference_type, reference_id, kind)` makes a second credit impossible even
  under a bug. `closed_at` is the service's own retirement (a cancel before dispatch), so a
  credential retired that way has no Provider answer and answers `409` rather than a repeat.
- **Top-Up credit** — `topups.gateway_reference` unique plus the ledger unique key make a double
  callback harmless (`AC-WALLET-008`).
- **Withdrawal** — `withdrawal_claims.ledger_entry_id` unique plus `FOR UPDATE` on the Provider's
  ledger rows; concurrent requests serialize on the rows or collide on the index, so they cannot
  claim the same earning (`AC-SETTLE-010`). The service reserves inside one transaction: lock,
  derive available, pick the oldest whole earnings, write the withdrawal and its claims. `T-013`
  owns the PostgreSQL proof (`TestWithdrawal_ConcurrentClaimsPostgres`); the unit and repository
  proofs of the same reservation are `T-009`'s.
- **Re-bind** — the counter increments in the same statement that rewrites `client_mac`
  (`AC-STORE-008`), avoiding a read-then-write race. The statement and the credential's binding are
  one transaction, so a failed credential update does not spend a re-bind on the old address. The
  Provider delivery runs after that commit (ADR 0002: an external side effect cannot roll back), and
  a failed delivery leaves the stored binding for the retry sweep. For a pull Provider whose
  credential the router already answered, the credential is reopened (`acknowledged_at` cleared) so
  the next document serves the new MAC with the same password (`AC-ORDER-016`).
- **Narrow writes** — every write on the Provider and Product aggregates names its columns, so one
  operation cannot carry a value it read earlier back over another's (ADR 0007). The precondition
  travels from the service as a parameter (`ProductPatch.StatusFrom`,
  `ProviderRepository.Decide(…, from)`, `OrderRepository.CancelIfPaid(…, from)`), so the repository
  holds no transition rule of its own.
- **A write that matched nothing** — the repository asks the row before answering, because MySQL
  counts changed rows while PostgreSQL and SQLite count matched rows: a deleted row is `404`, a
  precondition that no longer holds is `409`, and a write of the values already stored is a no-op
  (ADR 0008). A patch that carries facts *together with* a status change is one statement, so a lost
  race there is `409`: the facts were not written either, and answering a no-op would claim them. One
  shared helper (`db.RowExists`) answers "is the row gone" for the aggregates that only need that;
  the Order cancel scopes its re-read to the owning Account, so it cannot use `RowExists`:
  `explainCancelMiss` answers `ErrOrderGone` for a row that is gone and `ErrOrderPreconditionChanged`
  for one that moved on, and the service turns the re-read row into `200` (a repeat) or `409`
  (dispatched). The Order cancel is therefore ADR 0008's facts-with-status case, recorded in
  [ADR 0009](../../adr/0009-answer-a-cancel-miss-from-the-scoped-row.md): an existing row that
  already holds the target state is an error, not a silent no-op, because the caller's transaction
  carries the refund and a no-op would report money the move did not earn.

### Security and Authorization

- Private routes sit on the authenticated group; `provider` routes additionally require a membership
  resolved from the token's Account, never from a request field (`AC-PROV-011`).
- Admin-only operations (`API-PROV-003`, `API-PROV-004`, `API-CATALOG-003`, `API-CATALOG-004`,
  `API-SETTLE-004`) reject `provider` and `customer_service` with `403` (`AC-PROV-013`,
  `AC-SETTLE-008`). `AC-CATALOG-010` is the same rule seen from the Product route: a Provider that
  sends `margin` on `API-CATALOG-002` is refused there too, so the two criteria share one refusal
  rather than describing two.
- Customer-Service adjustments are capped in the service, not the handler; the actor id is written on
  every entry, so no adjustment is unattributable (`AC-WALLET-012`, `AC-WALLET-013`).
- Credential passwords use `secretbox` (AES-256-GCM) with an associated-data binding to the Order id,
  so a copied ciphertext cannot be replayed onto another Order; plaintext exists only in memory
  during dispatch and in the owning session's response. The credential is attached to a status body
  by the order domain's implementation of store's `OrderGateway`, and only while the Order is
  `active`; another session's read finds no Order (`AC-ORDER-015`, `AC-ORDER-017`).
- The Tripay callback verifies HMAC over the **raw** body before any parsing side effect; the private
  key is configuration, never logged.
- The provisioning pull token is compared by hash, is rotatable, and is separate from any access
  token; the router document contains no other Provider's credentials.
- The Storefront response is built from an explicit projection, so bank, adapter, margin, and base
  price cannot leak by accident (`AC-STORE-003`).

### Observability

- Order timeline rows are the product-visible audit trail (`AC-ORDER-019`); the same rows are the
  support answer to "where is my money".
- Structured warnings on adapter failure, acknowledgement of an unknown credential, blocked
  withdrawal, invalid callback signature, and refund above the cap — all carrying ids, never
  credentials.
- Request ids propagate through repositories via `db.WithContext`, so one checkout is greppable
  across domains.
- No new metrics endpoint; failures are visible through the standard error log fields and the
  timeline, as elsewhere in this service.

## Requirement Traceability

| Requirement | Contract operations | Design component | Verification level |
|---|---|---|---|
| `REQ-PROV-001` | `API-PROV-001`–`API-PROV-003` | `provider.service.Apply`, `Decide`; `ProviderMember` | unit + integration |
| `REQ-PROV-002` | `API-PROV-004` | `Provider.sales_suspended`, `Provider.settlement_frozen` | unit + integration |
| `REQ-PROV-003` | `API-PROV-001`–`API-PROV-005`, `API-SETTLE-004` | `middleware.ProviderScope`; role checks per route group | middleware + integration |
| `REQ-CATALOG-001` | `API-CATALOG-001`, `API-CATALOG-002` | `catalog.service.Create`, `Update`; `products.profile_ref` | unit + integration |
| `REQ-CATALOG-002` | `API-CATALOG-001`–`API-CATALOG-004`, `API-ORDER-001` | `catalog.service.price`; `orders` snapshot columns | unit + integration |
| `REQ-STORE-001` | `API-STORE-001` | `catalog.service.Storefront`; public projection | unit + integration |
| `REQ-STORE-002` | `API-STORE-002`–`API-STORE-004` | `store.service`; `portals.Classify` | unit + integration |
| `REQ-STORE-003` | `API-ORDER-001`, `API-WALLET-002` | `order.service.Checkout`; `wallet.service.RequestTopUp` | integration |
| `REQ-WALLET-001` | `API-WALLET-001` | `wallet.service`; `ledger_entries`; row lock in `Checkout` | unit + repository + PostgreSQL |
| `REQ-WALLET-002` | `API-WALLET-002`–`API-WALLET-004` | `wallet.service.RequestTopUp`, `HandleCallback`; `pkg/tripay` | unit + integration |
| `REQ-WALLET-003` | `API-WALLET-005`, `API-WALLET-006` | `wallet.service.ManualTopUp`, `Adjust` | unit + integration |
| `REQ-ORDER-001` | `API-ORDER-001`, `API-ORDER-002` | `order.service.Checkout`, `Cancel` | unit + integration + PostgreSQL |
| `REQ-ORDER-002` | `API-ORDER-001`, `API-ORDER-002`, `API-PROV-006`, `API-PROV-007` | `provisioning.service`; `provisioning.Adapter` (gRPC, pull); retry scheduler | unit + integration |
| `REQ-ORDER-003` | `API-STORE-003`, `API-STORE-004`, `API-PROV-007` | `store.service.SessionStatus`, `Rebind`; `credentials.bound_mac` | unit + integration |
| `REQ-ORDER-004` | `API-ORDER-003`, `API-ORDER-004`, `API-CS-001` | `order_events`; CS projections | unit + integration |
| `REQ-SETTLE-001` | `API-PROV-007`, `API-CS-002`, `API-SETTLE-001` | `wallet` earning/reversal entries; `ResultSink` | unit + integration |
| `REQ-SETTLE-002` | `API-SETTLE-001`–`API-SETTLE-004` | `settlement.service`; `withdrawals`, `withdrawal_claims` | unit + integration + PostgreSQL |

## Acceptance Verification Map

| AC | Method | Planned evidence |
|---|---|---|
| `AC-PROV-001` | integration | `TestProviderApply_CreatesPending`, `TestProviderApply_SecondApplicationConflicts` |
| `AC-PROV-002` | integration | `TestStorefront_UnapprovedProviderIsNotFound`; `TestCheckout_UnapprovedProviderRejected` is `T-007`'s half |
| `AC-PROV-003` | integration | `TestProviderDecision_GrantsProviderRole` |
| `AC-PROV-004` | unit | `TestProviderApply_BankHolderMismatchRejected` |
| `AC-PROV-005` | unit | `TestProviderDecision_RejectRecordsReason` |
| `AC-PROV-006` | integration | `TestWithdrawal_UnapprovedProviderBlocked` |
| `AC-PROV-007` | integration | `TestProviderSwitches_SalesSuspendedBlocksCheckout` |
| `AC-PROV-008` | integration | `TestProviderSwitches_SuspendedProviderStillProvisions` |
| `AC-PROV-009` | integration | `TestProviderSwitches_FrozenSettlementBlocksWithdrawal` |
| `AC-PROV-010` | unit | `TestProviderSwitches_Independent` |
| `AC-PROV-011` | integration | `TestProviderScope_CrossProviderForbidden` |
| `AC-PROV-012` | middleware | `TestProviderScope_MissingMembershipForbidden` |
| `AC-PROV-013` | integration | `TestProviderScope_ProviderCannotDecide` |
| `AC-CATALOG-001` | unit | `TestProductCreate_RequiresDeclaredFacts` |
| `AC-CATALOG-002` | integration | `TestProductPublish_RequiresApprovedProvider` |
| `AC-CATALOG-003` | integration | `TestProductArchive_HidesFromStorefront`, `TestProductStatus_OnlyListedTransitions` for the Storefront half; `TestCheckout_ReplayAfterProductArchived` for an accepted Order |
| `AC-CATALOG-004` | integration | `TestCheckout_UnknownProductNotFound` |
| `AC-CATALOG-005` | unit | `TestPrice_ProviderMarginDefault`, `TestPrice_ProviderMarginChangeRepricesTheStorefront` |
| `AC-CATALOG-006` | unit | `TestPrice_ProductOverrideWins` |
| `AC-CATALOG-007` | unit | `TestMargin_RejectsOutOfBounds` |
| `AC-CATALOG-008` | repository + integration | `TestOrder_SnapshotUnaffectedByPriceChange` |
| `AC-CATALOG-009` | integration | `TestCheckout_ChargesDisplayedFinalPrice` |
| `AC-CATALOG-010` | handler | `TestMargin_ProviderRoleForbidden`, `TestCatalogUpdate_ProviderMarginIsForbidden`, `TestCatalogCreate_ProviderMarginIsForbidden`, `TestCatalogUpdate_ProviderMarginForbiddenEndToEnd` |
| `AC-STORE-001` | integration | `TestStorefront_ListsPublishedProducts` |
| `AC-STORE-002` | integration | `TestStorefront_UnapprovedProviderIsNotFound` |
| `AC-STORE-003` | unit | `TestStorefront_OmitsPrivateFields` |
| `AC-STORE-004` | integration | `TestStorefront_SalesSuspendedNotPurchasable` |
| `AC-STORE-005` | integration | `TestCaptiveSession_Create` |
| `AC-STORE-006` | unit | `TestPortalRuntime_ClassifiedFromUserAgent` |
| `AC-STORE-007` | integration | `TestCaptiveSession_ExpiredRejectsCheckout`, `TestCheckout_ExpiredSessionLeavesNoOrder` |
| `AC-STORE-008` | integration | `TestRebind_BudgetExhausted` |
| `AC-STORE-009` | unit + integration | `TestCaptiveSession_DoesNotEchoClientValues` |
| `AC-STORE-010` | integration | `TestCheckout_FromPortalTokenWithoutApp` |
| `AC-STORE-011` | integration | `TestCheckout_AfterPortalRegistration` |
| `AC-STORE-012` | integration | `TestCheckout_IgnoresCookies`, `TestCheckout_FromPortalTokenWithoutApp` |
| `AC-WALLET-001` | unit + repository | `TestLedger_BalanceIsSumOfEntries` |
| `AC-WALLET-002` | unit + integration | `TestCheckout_InsufficientBalanceWritesNothing`, `TestCheckout_InsufficientBalanceReturns402` |
| `AC-WALLET-003` | integration | `TestWallet_OtherAccountNotFound` |
| `AC-WALLET-004` | PostgreSQL | `TestWallet_DebitConcurrentPostgres` |
| `AC-WALLET-005` | integration | `TestTopUpRequest_ReturnsLocalQr` |
| `AC-WALLET-006` | unit | `TestTripayCallback_RejectsBadSignature` |
| `AC-WALLET-007` | unit | `TestTripayCallback_UnknownReference` |
| `AC-WALLET-008` | integration | `TestTripayCallback_DuplicateCreditsOnce` |
| `AC-WALLET-009` | unit | `TestTripayCallback_AmountMismatch` |
| `AC-WALLET-010` | unit | `TestTripayCallback_ExpiredTopUp` |
| `AC-WALLET-011` | unit | `TestTopUpRequest_Bounds` |
| `AC-WALLET-012` | integration | `TestManualTopUp_RecordsActor` |
| `AC-WALLET-013` | unit | `TestWalletAdjust_CapAppliesToCustomerService` |
| `AC-WALLET-014` | unit | `TestWallet_NoSensitiveFields` |
| `AC-ORDER-001` | integration | `TestCheckout_CreatesPaidOrderAndSingleDebit` |
| `AC-ORDER-002` | middleware | `TestCheckout_RequiresAccessToken` |
| `AC-ORDER-003` | integration | `TestCheckout_IdempotentReplay` |
| `AC-ORDER-004` | unit | `TestCheckout_IdempotencyConflict` |
| `AC-ORDER-005` | PostgreSQL (`T-013`) | `TestCheckout_ConcurrentIdempotencyPostgres` |
| `AC-ORDER-006` | unit + repository | `TestCheckout_CredentialStoredEncrypted` |
| `AC-ORDER-007` | service + repository | `TestCheckout_GrpcAdapterReturnsActive` |
| `AC-ORDER-008` | service + repository | `TestCheckout_PullAdapterReturnsProvisioning` |
| `AC-ORDER-009` | unit | `TestProvisioning_RetryReusesCredential` |
| `AC-ORDER-010` | service + repository | `TestProvisioning_DefinitiveRejectionRefundsOnce` |
| `AC-ORDER-011` | service + repository | `TestProvisioning_TimeoutKeepsOrderProvisioning` |
| `AC-ORDER-012` | service + repository | `TestProvisioning_RetryWindowExhausted` |
| `AC-ORDER-013` | integration | `TestCancel_BeforeDispatchRefunds`, `TestCancel_AnswersFromCommittedFacts` |
| `AC-ORDER-014` | integration | `TestCancel_AfterDispatchConflicts`, `TestCancel_LostRaceToDispatchConflicts`, `TestCancel_LostRaceAnswersFromStoredRow` |
| `AC-ORDER-015` | service + repository | `TestSessionStatus_CredentialOnlyForOwningSession`, `TestSessionStatus_ProjectsTheOrderAndCredential` |
| `AC-ORDER-016` | service + repository | `TestRebind_UpdatesCredentialBinding`, `TestRebind_ReopensAnAnsweredPullCredential`, `TestRebind_RecordsTheNewCredentialBinding`, `TestRebind_CredentialFailureRollsBackTheBudget` |
| `AC-ORDER-017` | service + repository | `TestSessionStatus_NoCredentialBeforeActive`, `TestSessionStatus_OrderWithoutCredentialRendersNone` |
| `AC-ORDER-018` | unit | `TestOrder_ExpiresAfterActivePeriod` |
| `AC-ORDER-019` | integration | `TestOrderTimeline_VisibleToOwnerAndCustomerService` |
| `AC-ORDER-020` | unit | `TestLogs_CarryNoCredentialOrAdapterSecret` |
| `AC-SETTLE-001` | integration | `TestProviderBalance_CreditsBasePriceOnly` |
| `AC-SETTLE-002` | integration | `TestProviderBalance_PendingUntilAccepted` |
| `AC-SETTLE-003` | integration | `TestProviderBalance_NoEntryOnRejection` |
| `AC-SETTLE-004` | integration | `TestOrderRefund_WritesReversalEntry` |
| `AC-SETTLE-005` | integration | `TestWithdrawal_RequestWithinPolicy` |
| `AC-SETTLE-006` | integration | `TestWithdrawal_HoldAndThresholdBlock` |
| `AC-SETTLE-007` | unit | `TestWithdrawal_NegativeBalanceBlocked` |
| `AC-SETTLE-008` | handler | `TestWithdrawal_ProviderCannotDecide` |
| `AC-SETTLE-009` | integration | `TestWithdrawal_DecisionRecordsActor` |
| `AC-SETTLE-010` | PostgreSQL (`T-013`) | `TestWithdrawal_ConcurrentClaimsPostgres` |
| `AC-SETTLE-011` | unit | `TestProviderBalance_ClaimedIsNotAvailable` |

## Verification Strategy

- **Unit**: price computation, margin bounds, runtime classification, payload validation, callback
  signature and amount rules, idempotency conflicts, adapter retry credential reuse, ledger
  derivation, withdrawal policy, log redaction.
- **Repository**: SQLite for the ledger, idempotency keys, and conditional acknowledgement updates.
- **Integration**: real repositories + services + handlers over SQLite for Provider decisions and
  switches, Storefront projections, captive sessions, checkout (both adapters with fake adapters),
  refunds, and settlement decisions.
- **PostgreSQL** (`TEST_POSTGRES_DSN`, `make test-integration-pg`): the row-lock and partial-unique
  claims that SQLite cannot observe — Wallet debit, idempotent checkout, withdrawal claims.
- **Runtime**: generated Swagger compared with the contract for the 31 operations and the five new
  codes; the API booted against PostgreSQL with `database.sync: false` after `make migrate-apply`,
  then a walked portal flow using a fake Tripay callback and a fake provider adapter.
- **Template**: `KOPINETGO-2024` page exercised manually against the booted API for Storefront render
  and status polling; the device matrix in the risks below is a recording task, not a test.

## Risks and Tradeoffs

- **Credential passwords are reversible by necessity** (`AC-ORDER-006`, `AC-ORDER-009`). AES-256-GCM
  with associated data bound to the Order limits blast radius, but a database plus key compromise
  yields usable hotspot credentials for their validity window; short validity and MAC binding are the
  compensating controls. This is the repository's first field-level encryption and the reason
  `internal/pkg/secretbox` exists.
- **Pull provisioning latency is customer-visible.** A just-paid Order on a pull Provider is unusable
  for up to one poll interval (target ≤30 s, enforced by onboarding, not by code). The portal shows
  progress with polling instead of the template's credential error, which is a template change to be
  reviewed alongside the endpoint work.
- **Portal runtime assumptions are unverified on devices.** That the OS captive sheets block custom
  schemes and storage is a claim from platform documentation, not a measurement here. The design
  degrades safely (web checkout is the primary path), but the 5-device matrix must run before the
  handoff button is enabled for `browser`.
- **RouterOS script generation is brittle.** Quoting, version differences, and `fetch` capabilities
  vary; the generator is covered by golden-file tests and the adapter contract is also available as
  JSON for Providers that run a local agent. A wrong script fails safe: nothing is acknowledged, the
  Order stays `provisioning`, and the retry window covers the repair.
- **No usage accounting** (`D22`): a Provider is paid for the issued credential. Complaints about
  unused vouchers are resolved with the timeline and the Provider's own router logs, not with
  platform evidence.
- **Provisional defaults are business knobs.** Hold, threshold, cap, and expiry live in
  `marketplace.*`; changing them changes money behaviour, so each change is a review, not a config
  tweak.
- **The five new result codes extend a shared enum.** They are stable once shipped; a rename would be
  a breaking contract change.
- **The Product status crosses the price seam as a string.** `dto` in this repository never imports
  `entity`, so `PriceQuote.ProductStatus` carries the rendered value and `order.Checkout` compares it
  against `catalog.entity.ProductStatusPublished`. That is one comparison in one place; typing it
  would mean the first `dto → entity` import in the tree, a repository-wide convention change this
  ticket does not make. If one is wanted, it changes every domain's `dto` together.
- **Two ports are named `ProviderGateway`.** `catalog` has the repository-backed one its writes read;
  `order` has the service-backed one whose `Sellable` method checkout gates on. They are different narrow views of
  the same concept, kept per consumer so neither drags the other's dependencies in; the package
  qualifies the name.
- **`payment` stays a stub.** This feature deliberately adds `wallet` rather than retrofitting the
  example `payments` table, so two money-shaped tables coexist until the example is retired.
- **The hotspot template is third-party material** with redistribution restrictions; the Storefront
  changes stay inside this private repository (see the root `README.md`).

## Blocking Design Questions

None. Remaining choices (domain split, port direction, table shapes, `secretbox`, polling) follow
from approved requirements, the four ADRs above, and repository conventions.

| ID | Question | Controls | Requested reference/example | Owner | Status | Resolution |
|---|---|---|---|---|---|---|
| — | None | — | — | — | Closed | — |

## Approval

- [x] Requirements are Approved and identified by revision.
- [x] Architecture Decision Scan is complete.
- [x] Visual Architecture Check is complete.
- [x] Required ADRs are Accepted (0003–0006, plus 0007 for margin ownership, 0008 for how a
  write that matched nothing is reported, and 0009 for the cancel miss).
- [x] Applicable API contract is Approved and revision-pinned above.
- [x] Every triggered visual concern has a meaningful view (durable or feature-local).
- [x] Every requirement maps to one design component.
- [x] Every acceptance criterion has a verification method.
- [x] Public contracts, migrations, failures, security, and concurrency are addressed.
- [x] Blocking Design Questions is `None`.
- [x] No new observable behavior exists only in design.
- **Approved by**: Product owner (grill session)
- **Approved at**: 2026-12-23
