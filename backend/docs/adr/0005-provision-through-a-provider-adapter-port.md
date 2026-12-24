# 0005. Provision hotspot credentials through a provider adapter port

- **Status**: Accepted
- **Date**: 2026-12-23
- **Deciders**: Product owner (grill session), engineering
- **Related ADRs**: [0003](0003-serve-captive-checkout-on-the-web.md),
  [0004](0004-credit-provider-earnings-at-provisioning.md)
- **Diagram**: [0001. Captive checkout to provisioning](../diagram/0001-captive-checkout-to-provisioning.md)

## Context

A paid Order must become a credential that one Provider's router will accept. The repository contains
no RouterOS, RADIUS, or SSH integration; the hotspot templates are static files, and the router is the
only component that can authenticate a hotspot user.

Providers are small operators on consumer connections. Their routers are frequently behind carrier
NAT, have no inbound port, and change address. Whatever mechanism is chosen must work for a Provider
that can reach the internet but cannot be reached, and must not require it to reconfigure its AAA
before it has sold anything.

Two operational facts further constrain the choice. The credential has to be re-sendable: the first
attempt may time out after the router applied it, and the retry must not create a second user. And the
credential is a password, so if the service stores it, it stores it reversibly — which is a real risk
it would otherwise avoid.

## Decision

The service owns credential generation. Exactly one credential is generated per Order, at checkout,
and persisted: the username is globally unique, the password is stored with AES-256-GCM from
`internal/pkg/secretbox` with associated data bound to the Order id, and every retry re-dispatches the
same pair. Adapters are required to upsert by username, which makes duplicate delivery harmless.

Delivery lives behind a `provisioning.Adapter` port with two implementations:

- **gRPC** — the Provider hosts a small service with a client certificate registered at approval; the
  call is synchronous, so an accepted Order is `active` before checkout returns.
- **Pull** — the Provider's router fetches a RouterOS script (or a JSON document for local agents)
  from a per-Provider, rotatable token endpoint, applies it, and acknowledges through a second call.
  Pull is asynchronous by nature; the Order stays `provisioning` until the acknowledgement arrives.

Acknowledgement is the only signal that counts. Acceptance writes the Provider earning (ADR 0004) and
moves the Order to `active`; a definitive rejection refunds the Wallet; a timeout changes nothing and
schedules a retry inside a bounded window, after which the Order is handed to support rather than
silently refunded. RADIUS is not used in the first version.

## Consequences

**Positive**
- No Provider has to open a port or accept an inbound connection; pull works from behind NAT.
- One credential per Order and upsert-by-username make retries, duplicate acknowledgements, and lost
  responses safe without distributed locking.
- The two adapters share one contract, so a Provider can start with pull and move to gRPC later.
- Only the Order owner's own session can read the credential, and it is bound to that device.

**Negative / tradeoffs**
- Credentials are stored reversibly. A database plus key compromise yields usable hotspot access for
  the validity window; short validity and MAC binding are the only mitigations.
- Pull introduces customer-visible latency between payment and internet, and the portal must show
  progress instead of an error.
- The RouterOS script is fragile: quoting, version differences, and `fetch` capabilities vary, so the
  generator needs golden tests and a JSON path for Providers with agents.
- The acknowledgement is trusted at face value; a Provider that applies the script and reports
  `rejected` gets a refund while its router may still accept the user.
- Shipping a per-Provider pull token in a URL means it can appear in Provider logs; rotation is the
  only remedy.
- A Provider that never polls leaves Orders in `provisioning` until the retry window expires.

**Neutral**
- The port is defined by the consumer: the acknowledgement handler depends on a small `ResultSink`
  interface that the order domain implements, so no package imports back into `order`.
- Provisioning attempts, last error, and acknowledgement time are stored on the credential row, which
  is also the support timeline.
- A new secret box package exists only because this feature needed reversible storage; it is not a
  general field-encryption layer.

## Alternatives considered

- **Push directly through the RouterOS API** — rejected: it needs each Provider's router to accept
  inbound connections on a management port, which consumer connections behind carrier NAT cannot
  provide, and it hands the service credentials to every router.
- **Pre-provision a stock of credentials per Product** — rejected: a stock credential is generic, so it
  cannot be bound to the session and device that paid (ADR 0003), and unused stock is both inventory
  risk and a leak surface.
- **RADIUS with this service as the authorization server** — rejected for the first version: it is the
  cleanest long-term answer, but it requires every Provider to reconfigure AAA before selling, and the
  marketplace has no leverage at that point.
- **Let the Provider generate the credential and return it** — rejected: naming and profile rules would
  differ per Provider, uniqueness could not be guaranteed, and retries would depend on Provider-side
  deduplication that cannot be tested from here.
