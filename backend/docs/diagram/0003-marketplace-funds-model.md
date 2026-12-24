# 0003. Marketplace funds model

- **ADR reference**: [0004. Credit provider earnings at provisioning and hold settlement before payout](../adr/0004-credit-provider-earnings-at-provisioning.md)
- **Related diagram**: [0002. Order and credential state model](0002-order-and-credential-state-model.md)
- **Purpose**: The entities that hold money and how an amount travels from a top-up to a provider
  payout, including holds, claims, and reversals.

This view is about money only. Transport and retry behaviour are in 0001 and 0002.

## Data Model

```mermaid
erDiagram
  ACCOUNT ||--o{ LEDGER_ENTRY : owns
  PROVIDER ||--o{ LEDGER_ENTRY : earns
  ACCOUNT ||--o{ TOPUP : requests
  TOPUP ||--o| LEDGER_ENTRY : credits
  ACCOUNT ||--o{ ORDER : places
  PROVIDER ||--o{ ORDER : sells
  ORDER ||--o{ LEDGER_ENTRY : references
  PROVIDER ||--o{ WITHDRAWAL : requests
  WITHDRAWAL ||--o{ WITHDRAWAL_CLAIM : reserves
  LEDGER_ENTRY ||--o| WITHDRAWAL_CLAIM : claimed_by

  LEDGER_ENTRY {
    string owner_type
    bigint owner_id
    string kind
    bigint amount
    string reference_type
    bigint reference_id
    timestamptz available_at
  }
  TOPUP {
    string reference
    bigint amount
    string status
    timestamptz expires_at
  }
  ORDER {
    bigint final_price
    bigint base_price
    string status
  }
  WITHDRAWAL {
    bigint amount
    string status
    bigint decided_by
  }
```

## Funds Flow

```mermaid
flowchart LR
  Bank["Customer bank or e-wallet"] -->|"Tripay callback"| TopUp["TopUp paid"]
  TopUp -->|"credit entry"| Wallet["Account wallet"]
  Wallet -->|"debit entry on checkout"| Order["Order paid"]
  Order -->|"provisioning accepted"| Earn["Provider earning entry (base price)"]
  Earn -->|"available_at passed"| Held["Held then available"]
  Held -->|"withdrawal requested"| Claim["Entry claimed"]
  Claim -->|"admin approves"| Payout["Settlement to bank"]
  Claim -->|"admin rejects"| Held
  Order -->|"definitive rejection"| Refund["Wallet refund entry"]
  Earn -->|"support refund reversal"| Negative["Negative provider balance"]
```

Invariants:

- A balance is a sum of entries; nothing mutates a stored total.
- Margin between `base_price` and `final_price` never becomes a Provider entry.
- Each entry is claimed by at most one withdrawal.
- A reversal may push a Provider Balance negative, which blocks further withdrawals.
