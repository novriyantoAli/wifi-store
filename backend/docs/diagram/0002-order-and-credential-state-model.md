# 0002. Order and credential state model

- **ADR reference**: [0004. Credit provider earnings at provisioning and hold settlement before payout](../adr/0004-credit-provider-earnings-at-provisioning.md)
- **Related diagram**: [0001. Captive checkout to provisioning](0001-captive-checkout-to-provisioning.md),
  [0003. Marketplace funds model](0003-marketplace-funds-model.md)
- **Purpose**: The lifecycle of one Order and the credential that fulfils it, including which failures
  move money and which do not.

This view covers state and failure only. The request path is 0001; balances and entries are 0003.

## Lifecycle

```mermaid
stateDiagram-v2
  [*] --> paid: checkout debits wallet and stores credential
  paid --> active: provider applied (gRPC or pull ack)
  paid --> provisioning: dispatched to pull provider
  paid --> cancelled: customer cancels before dispatch
  provisioning --> active: acknowledgement
  provisioning --> provisioning: retry after unavailable
  provisioning --> rejected: definitive rejection refunds wallet
  provisioning --> manual_review: retry window exhausted
  manual_review --> rejected: support refunds
  manual_review --> active: late acknowledgement
  active --> expired: product active period elapsed
  cancelled --> [*]
  rejected --> [*]
  expired --> [*]
```

```mermaid
stateDiagram-v2
  state "Credential (one per Order)" as Cred {
    [*] --> prepared: username and encrypted password
    prepared --> dispatched: adapter call or pull script served
    dispatched --> dispatched: retry reuses the same pair
    dispatched --> acknowledged: provider reports applied
    dispatched --> refused: provider reports rejected
    acknowledged --> bound: session re-binds to a new address
  }
```

## Failure Handling

```mermaid
flowchart TD
  A["Dispatch attempt"] --> B{"Adapter answer"}
  B -->|"applied"| C["Order active, provider earning written"]
  B -->|"rejected (definitive)"| D["Order rejected, wallet refunded once, no earning"]
  B -->|"timeout or unavailable"| E{"Retry window open?"}
  E -->|"yes"| F["Order stays provisioning, retry scheduled"]
  F --> A
  E -->|"no"| G["Order manual_review, no refund, support queue"]
  D --> H["Portal shows refunded balance"]
  G --> I["Portal shows support message"]
```

Invariants:

- Exactly one credential row exists per Order; retries never add a row.
- Only a definitive rejection refunds automatically; silence never does.
- `manual_review` never moves money on its own.
- `expired` is informational: the marketplace does not revoke what the router already holds.
