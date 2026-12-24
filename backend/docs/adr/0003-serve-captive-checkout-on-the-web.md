# 0003. Serve captive checkout on the web and hand off to the app only from a real browser

- **Status**: Accepted
- **Date**: 2026-12-23
- **Deciders**: Product owner (grill session), engineering
- **Related ADRs**: [0004](0004-credit-provider-earnings-at-provisioning.md),
  [0005](0005-provision-through-a-provider-adapter-port.md),
  [0006](0006-model-providers-as-an-aggregate-with-membership.md)
- **Diagram**: [0001. Captive checkout to provisioning](../diagram/0001-captive-checkout-to-provisioning.md)

## Context

The hotspot page that a customer meets is served by the Provider's MikroTik router and only exists
while the device has no internet. The marketplace needs that customer to pick a Product, pay from a
Wallet held by this service, and end up with working internet — without typing a credential they were
never shown and without leaving a page that may be running inside an operating system's captive
assistant.

Four constraints bound the solution space:

- The page is presented either by the OS captive sheet (iOS Captive Network Assistant, Android
  CaptivePortalLogin) or by a normal browser. The sheets are WebViews with reported restrictions:
  custom-scheme navigation to installed apps is blocked, storage is not durable, and timers are
  throttled in the background.
- The device is on a network whose walled garden admits, at best, the Provider's own router plus
  whatever domain the Provider chose to allow. A redirect to a payment gateway's hosted page, or a
  fetch to an arbitrary host, fails.
- The router is the only place a credential can be honoured, and the marketplace cannot dictate its
  configuration — Providers onboard with whatever RouterOS build they already run.
- A customer must be able to buy with no application installed, on any device, or the walk-in
  business this marketplace exists for never converts.

## Decision

Captive checkout is a web flow served by this API inside the walled garden. The Provider's page lists
that Provider's published Products and asks the API for a **Captive Session**; the session carries an
opaque id, the Provider, the client address the router reported, and a server-classified
**Portal Runtime**. The session id is the page's only identity, so nothing is stored on the device.

Checkout, including Registration through the existing phone/OTP endpoints and Top-Up through a
locally rendered Tripay QR, happens in the same page. After payment the API generates one Hotspot
Credential bound to the Captive Session, and the page polls the session status; when the Order is
`active` the page fills its existing login form and submits it, so the router sees an ordinary hotspot
login.

Handing off to the companion Android application is offered **only** when the Portal Runtime
classifies as `browser`, and even then it is a preference: the page remains the primary path.

## Consequences

**Positive**
- The paying path works on every platform and with no installation, including iOS and desktop.
- Payment and access stay inside one origin the Provider can allow, so no gateway redirect or
  third-party script is needed.
- The customer never types a credential that can be mistyped in front of a router; the page submits
  what the API issued.
- One API serves both the portal and the application, so the application is an optional client
  rather than a separate product.

**Negative / tradeoffs**
- The web checkout must support registration and top-up itself, which is materially more work than
  "open the app": phone entry, OTP, password, and a QR the customer may have to pay from another
  device.
- Access depends on a poll interval after payment for pull Providers, so "paid" and "online" are
  visibly different moments for up to one poll.
- Binding the credential to the reported client address is a platform assumption: private Wi-Fi
  addresses rotate, which forces a bounded re-bind budget and a support question the marketplace
  would rather not have.
- The app handoff is often unavailable exactly when it is most convenient, and its availability
  depends on classification heuristics that differ per OS version.

**Neutral**
- The page stores nothing; the session id travels in the URL, so a reload resumes the flow and a
  shared link resumes it too, which is why the id is opaque and short-lived.
- Portal Runtime and its handoff rule are recorded per session, so a misclassification is visible per
  customer rather than inferred from aggregate behaviour.

## Alternatives considered

- **Return a typed credential to the customer** — rejected: it repeats the failure this marketplace
  is replacing (a credential the customer must copy from another screen into a captive portal), and
  it forces pre-provisioned stock because the router cannot be told to create the user on the spot.
- **Authorize by MAC address at the router (`login-by=mac`)** — rejected: it requires a specific
  router configuration per Provider, breaks when the device rotates its address, and lets a
  neighbour who spoofs an authorized address ride an Order that someone else paid for.
- **Application-only purchase** — rejected: no iPhone customer and no reluctant installer can buy, in
  the one moment when intent is highest and no alternative network is available.
- **RADIUS authorization from this service** — rejected: it means reconfiguring every Provider's AAA
  at onboarding, which the marketplace cannot assume and Providers have no incentive to do before
  they have sold anything.
- **Hosted payment page redirect** — rejected: the walled garden blocks it, and a redirect leaves the
  customer with no way back to the page that would have logged them in.
