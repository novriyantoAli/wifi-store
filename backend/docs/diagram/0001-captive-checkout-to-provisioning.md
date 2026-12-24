# 0001. Captive checkout to provisioning

- **ADR reference**: [0003. Serve captive checkout on the web and hand off to the app only from a real browser](../adr/0003-serve-captive-checkout-on-the-web.md)
- **Related diagram**: [0002. Order and credential state model](0002-order-and-credential-state-model.md),
  [0003. Marketplace funds model](0003-marketplace-funds-model.md)
- **Purpose**: Who talks to whom while a paying customer becomes an authenticated hotspot user, and
  where the boundaries of this service, the Provider's router, and the payment gateway sit.

This view is for the money-and-access path only. Credential lifecycle edges are in 0002 and the ledger
entities are in 0003; this diagram deliberately does not repeat them.

## System Context

```mermaid
flowchart LR
  subgraph ClientBoundary["Client Boundary"]
    Page["Provider captive page (walled garden)"]
    App["WiFi Store app (optional)"]
  end

  subgraph ServiceBoundary["Marketplace Service"]
    API["HTTP API"]
    DB[("PostgreSQL ledger and orders")]
    Pull["Provisioning pull endpoint"]
  end

  subgraph ProviderBoundary["Provider Boundary"]
    Router["Hotspot router"]
    Gateway["Provider gRPC endpoint (optional)"]
  end

  Pay["Tripay gateway"]

  Page --> API
  App --> API
  API <--> DB
  Pay --> API
  Router --> Pull
  Pull --> DB
  API --> Gateway
  Router --> Page
```

## Primary Flow

```mermaid
sequenceDiagram
  autonumber
  participant Cust as Customer device
  participant Page as Captive page
  participant API as Marketplace API
  participant DB as Ledger and orders
  participant Pay as Tripay
  participant Prov as Provider surface

  Cust->>Page: Connect to hotspot, open portal
  Page->>API: POST /captive-sessions {provider_key, mac, ip}
  API-->>Page: session_id, portal_runtime, handoff_allowed
  Page->>API: GET /storefront/{provider_key}
  API-->>Page: products with final_price
  Cust->>API: Login or register (existing auth API)
  Cust->>API: POST /wallet/topups (optional)
  API->>Pay: create closed transaction
  API-->>Page: reference, qr_string, expires_at
  Pay-->>API: signed callback
  API->>DB: credit wallet once
  Cust->>API: POST /orders {product_id, captive_session_id}
  API->>DB: debit wallet, order paid, credential stored
  API->>Prov: dispatch credential
  alt gRPC provider
    Prov-->>API: applied
    API->>DB: order active, provider entry
  else pull provider
    Note over Prov,API: router fetches script, then acknowledges
    Prov->>API: GET script, POST ack
    API->>DB: order active, provider entry
  end
  Page->>API: GET /captive-sessions/{id} (poll every 3 s)
  API-->>Page: order active with credential
  Page->>Cust: fill login form, submit to router
```

Invariants this flow preserves:

- The page never receives a credential before the Order is `active`.
- A Wallet debit and an Order row are committed together, or neither exists.
- A Provider earning exists only after an acknowledgement, never after payment.
- The device's address is captured before payment and bound to the credential afterwards.
