# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repository root. This repo is single-context, so there is one glossary and
  no `GLOSSARY-MAP.md`. It covers Marketplace terms (Provider, Product, Storefront, Order, Wallet,
  Provider Balance, Settlement), authentication terms (Account, Login, OTP Challenge, Role), and the
  hotspot terms (Hotspot Login, Hotspot Credential, Captive Session, Portal Runtime).
- **`backend/docs/adr/`**: read ADRs that touch the area you are about to work in — especially
  [0001](../../docs/adr/0001-phone-otp-auth-and-jwt-tokens.md) (auth),
  [0002](../../docs/adr/0002-context-carried-transaction-seam.md) (transactions),
  [0003](../../docs/adr/0003-serve-captive-checkout-on-the-web.md) (captive handoff),
  [0004](../../docs/adr/0004-credit-provider-earnings-at-provisioning.md) (money),
  [0005](../../docs/adr/0005-provision-through-a-provider-adapter-port.md) (provisioning), and
  [0006](../../docs/adr/0006-model-providers-as-an-aggregate-with-membership.md) (identity).
- **`backend/docs/specs/`**: the versioned feature specs. `requirements.md` owns behavior,
  `api-contract.md` owns the wire surface, `design.md` owns the repository solution, and `tasks.md`
  is the ticket source. Start from `backend/docs/specs/README.md`.
- **`backend/docs/diagram/`**: durable Mermaid views of flows, state models, and the funds model.

If any of these files don't exist, **proceed silently**. Don't flag their absence; don't suggest
creating them upfront. The `/domain-modeling` skill (reached via `/grill-with-docs` and
`/improve-codebase-architecture`) creates them lazily when terms or decisions actually get resolved.

## File structure

Single-context repo. The code and its documentation live under `backend/`; the glossary and the
repository README stay at the root because they describe the product, not the Go service.

```
/
├── GLOSSARY.md                        ← the one glossary
├── README.md
├── KOPINETGO-2024/                    ← MikroTik hotspot templates (presentation only)
└── backend/
    ├── CLAUDE.md                      ← agent steering (AGENTS.md is a symlink to it)
    └── docs/
        ├── adr/                       ← 0000 template, 0001–0006 decisions
        ├── diagram/                   ← 0000 template, 0001–0003 views
        ├── specs/                     ← one package per feature: requirements, contract, design, tasks
        └── agents/                    ← issue tracker, triage labels, this file
```

`KOPINETGO-2024/` is **not** a bounded context: it is third-party static presentation material served
by MikroTik routers, with a redistribution restriction noted in the root `README.md`. Referencing it
is fine; treating its JavaScript as domain logic is not.

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test
name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly
avoids — for example `Account` (not "user"), `Product` (not "package" or "voucher"), `Order` (not
"transaction"), `Settlement` (not "payout"), `Transfer` (never for Settlement), and
`Hotspot Credential` (not "voucher code").

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language
the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_

## Verifying the portal

`KOPINETGO-2024/` is static assets with no build step, so its gate is `scripts/portal-check.sh`
(run by `make check`): `node --check` over every template script plus the browser-free client
behaviour tests in `KOPINETGO-2024/test/`. The page-level probe that needs a booted API, seeded
accounts and headless Chromium is `scripts/portal-walk/` — read its `README.md` before running it.

## Known discrepancies

- **ADR numbers are reused across two trails.** The hotspot templates cite "ADR 0005" for the
  `/active-period` endpoint and "ADR 0006" for login modes (`KOPINETGO-2024/config/data/voucher.js`,
  `KOPINETGO-2024/config/data/login.js`, `KOPINETGO-2024/login.html`,
  `KOPINETGO-2024/assets/voucher-client.js`). Those two decisions were **never written down** in this
  repository. The ADRs numbered 0005 and 0006 now hold unrelated decisions (provisioning port,
  provider identity), so those template comments do **not** point at a file. Do not renumber the
  ADRs to fix it; treat the template references as unresolved history.
- **The storefront contract in the templates is the marketplace one.** `KOPINETGO-2024/config/data/voucher.js`
  exposes `backendBaseUrl`, `providerKey` and `storefrontPath` (empty by default; the client derives
  `/storefront/<providerKey>` from `providerKey` when it is empty), and the page talks to
  `GET /storefront/{provider_key}`, the Captive Session routes, and the portal checkout routes. The
  old `/packages` and `/active-period` paths were never implemented by any backend and were removed
  by `T-012`; do not reintroduce them.
