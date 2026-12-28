# Architecture Decision Records

This directory holds the Architecture Decision Records (ADRs) for this service template. Each ADR
captures one durable architectural decision: the problem it solves, the option chosen, and the
tradeoffs accepted.

## Purpose

ADRs are the **immutable historical record** — they explain *why* the spec is shaped the way it is. When the PRD changes a decision, the old ADR is marked `Superseded` and a new ADR is written; ADRs are never edited after they reach `Accepted` status.

If you are a new engineer, read the ADR index below before diving into code or the 2,500-line PRD. The ADRs are short on purpose.

## Index

| #    | Title                                                                                     | Status   | Date       |
|------|-------------------------------------------------------------------------------------------|----------|------------|
| [0001](0001-phone-otp-auth-and-jwt-tokens.md) | Phone-number accounts with OTP-verified registration and JWT access tokens | Accepted | 2026-12-23 |
| [0002](0002-context-carried-transaction-seam.md) | Context-carried transaction seam for multi-repository writes | Accepted | 2026-12-23 |
| [0003](0003-serve-captive-checkout-on-the-web.md) | Serve captive checkout on the web and hand off to the app only from a real browser | Accepted | 2026-12-23 |
| [0004](0004-credit-provider-earnings-at-provisioning.md) | Credit provider earnings at provisioning and hold settlement before payout | Accepted | 2026-12-23 |
| [0005](0005-provision-through-a-provider-adapter-port.md) | Provision hotspot credentials through a provider adapter port | Accepted | 2026-12-23 |
| [0006](0006-model-providers-as-an-aggregate-with-membership.md) | Model providers as an aggregate with a membership-bound role | Accepted | 2026-12-23 |
| [0007](0007-let-catalog-write-the-admin-margin.md) | Let the catalog domain write the Admin-owned margin | Accepted | 2026-12-25 |
| [0008](0008-report-a-write-that-matched-nothing.md) | Report a write that matched nothing, and carry its precondition from the service | Accepted | 2026-12-25 |
| [0009](0009-answer-a-cancel-miss-from-the-scoped-row.md) | Answer a cancel miss from the scoped row, and treat the target state as an error | Accepted | 2026-12-27 |
| [0010](0010-reserve-whole-earnings-and-pay-what-was-reserved.md) | Reserve whole earnings, and pay exactly what was reserved | Accepted | 2026-12-27 |

## How to add an ADR

1. Copy [`0000-adr-template.md`](0000-adr-template.md).
2. Rename to `NNNN-kebab-case-title.md`, where `NNNN` is the next free 4-digit number.
3. Fill in Context, Decision, Consequences, Alternatives. Aim for 50–150 lines.
4. Set `Status: Proposed` while it is under review. Flip to `Accepted` when merged.
5. Add a row to the index table above.
6. If this ADR replaces an older one, set the old ADR's status to `Superseded by NNNN` and link both ways.

## Status lifecycle

```
Proposed  ──► Accepted ──► Deprecated
              │
              └─────────► Superseded by NNNN
```

- **Proposed** — under review, not yet binding.
- **Accepted** — the decision is in effect. ADR is immutable from this point.
- **Deprecated** — the decision is no longer recommended but no replacement exists yet.
- **Superseded by NNNN** — a new ADR replaces this one. Both records remain in the repo.

## Conventions

- Filenames: `NNNN-kebab-case-title.md`, zero-padded to 4 digits.
- One decision per ADR. If a decision splits naturally into two, write two ADRs.
- No edits to `Accepted` ADRs except metadata flips (status, links). Substantive changes require a new ADR.
- Cite the PRD section that codifies the decision.
- Cross-link related ADRs in the header.
