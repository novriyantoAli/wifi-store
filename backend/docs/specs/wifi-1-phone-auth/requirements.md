# Requirements: Phone-Number Registration and Login

- **Jira feature**: `WIFI-1`
- **Status**: Approved
- **Revision**: 2
- **Owner**: Product owner (WiFi Store), backend
- **PRD references**: — (scope established through the feature design interview)
- **API contract**: [api-contract.md](api-contract.md) — Required
- **Related ADRs**: [0001-phone-otp-auth-and-jwt-tokens.md](../../adr/0001-phone-otp-auth-and-jwt-tokens.md)
- **Related diagrams**: [Diagram index](../../diagram/README.md) — none; the state model and flow are feature-local in [design.md](design.md)

## Source Material

| Source | Reference | Used for |
|---|---|---|
| Jira | `WIFI-1` | feature scope |
| PRD | — | not available; behavior below is sourced from explicit product-owner decisions |
| Design interview | Decisions Q1–Q19, 2026-12-23 | every business rule, status, code, and default |
| Existing code | `internal/application/user/`, `internal/pkg/response/` | envelope, result-code, and domain conventions |

Anything not traceable to the decisions above is **not** a requirement.

## Purpose

Customers of the WiFi Store must be able to create an account and sign in with the phone number
they use to buy internet access, so purchases and sessions can be attributed to a person without
requiring an email address. The frontend must be able to complete and test the whole journey
before an SMS provider contract exists.

## Actors

- **Customer** — registers and logs in with their own phone number; may read and update their own
  profile and manage their own sessions.
- **API client** — first-party SPA or mobile app; holds the access token and rotates the refresh
  token.
- **SMS delivery channel** — delivers OTP codes; today the application log, later a carrier.
- **Operator** — not modelled yet. Reads accounts through existing `/users` endpoints once
  authenticated; no admin-only behaviour is introduced by this feature.

## Definitions

- **Account** — the record owning a phone number, password, role, and status.
- **Phone Number** — canonical E.164 identity; `0812…`, `62812…`, and `+62 812…` are the same
  number.
- **OTP Challenge** — a one-time code bound to one phone number and one registration.
- **Registration** — the two-step creation of an Account: submit details, then prove the phone.
- **Session** — the chain of rotated refresh tokens of one login.
- **Lockout** — temporary rejection of login after repeated wrong passwords.

## Scope

### Included

- Two-step registration with SMS-verified phone number.
- Resend of the registration code with a cooldown.
- Password login with failed-attempt lockout.
- Access-token issuance and verification, refresh-token rotation, single- and all-session logout.
- Reading the authenticated principal's profile.
- Requiring authentication on the existing `/users` and `/payments` routes.
- Removal of unauthenticated account creation and password change from the HTTP surface.

### Excluded

- Password reset / account recovery by SMS (follow-up feature).
- SMS provider integration (the `log` sender ships; a real provider is a later plug-in).
- Admin endpoints, role assignment, and role-based authorization beyond carrying the claim.
- gRPC authentication; changing an account's phone number.
- Per-IP rate limiting and Redis-backed session caching.
- Multi-factor login after registration.

## Assumptions

- Customers own exactly one account per phone number — Source: decision Q3 (unique identity).
- A code delivered to the log is an acceptable development stand-in for SMS — Source: decision Q7.
- `role` is carried in the token from day one even though only `customer` exists — Source:
  decision Q5.
- Revocation only needs to be enforced at refresh time, so a ≤15-minute access token window is
  acceptable — Source: decisions Q4, Q10; see ADR 0001.

## Business Rules

### REQ-AUTH-001: Registration is a two-step, phone-verified flow

The system must create a pending account and a code on registration, and activate the account
only when the code is verified.

#### Acceptance criteria

- `AC-AUTH-001`: Given a phone number with no account, when registration is submitted, then an
  account is stored with status `pending`, the response is `202` with code `ACCEPTED`, and a code
  is delivered.
- `AC-AUTH-002`: Given a pending account and the correct unexpired code, when verification is
  submitted, then the account becomes `active`, the response is `201` with code `CREATED`, and a
  token pair is returned.
- `AC-AUTH-003`: Given an existing `active` account, when registration is submitted with that
  phone number, then no account changes and the response is `409` with code
  `PHONE_ALREADY_REGISTERED`.
- `AC-AUTH-004`: Given an existing `pending` account, when registration is submitted again with
  that phone number, then name, email, and password are replaced, a new code is issued, and the
  response is `202` with code `ACCEPTED`.

### REQ-AUTH-002: Phone numbers are canonical and unique

The system must normalize every supplied phone number to E.164 (`+62…`) before storing or looking
it up, and must allow at most one non-deleted account per number.

#### Acceptance criteria

- `AC-AUTH-005`: Given an account registered with `0812-3456-7890`, when login is attempted with
  `6281234567890` or `+62 812 3456 7890`, then the same account is used.
- `AC-AUTH-006`: Given a value that is not a supported Indonesian mobile number, when registration
  or verification is submitted, then the response is `400` with code `INVALID_PHONE_NUMBER`, which
  is distinct from the `INVALID_PAYLOAD` used for body validation.
- `AC-AUTH-007`: Given any registration format accepted by `AC-AUTH-005`, when a second account
  would share the canonical number, then the response is `409` with code
  `PHONE_ALREADY_REGISTERED`.
- `AC-AUTH-031`: Given an email already owned by another account, when registration is submitted
  with it, then the response is `409` with code `EMAIL_ALREADY_REGISTERED`, distinguishable from
  the phone conflict without reading the message.

### REQ-AUTH-003: OTP challenges are hashed, single-use, and throttled

The system must keep at most one outstanding code per phone number and purpose, store only its
hash, and bound its lifetime and guesses.

#### Acceptance criteria

- `AC-AUTH-008`: Given a code older than its configured TTL (default 5 minutes), when verification
  is submitted with it, then the response is `422` with code `UNPROCESSABLE_ENTITY`.
- `AC-AUTH-009`: Given a challenge that has consumed the configured maximum attempts (default 5),
  when further verifications are submitted, then the response is `429` with code `RATE_LIMITED`
  and no code is accepted.
- `AC-AUTH-010`: Given a code issued less than the resend cooldown ago (default 60 seconds), when
  a resend is requested, then the response is `429` with code `RATE_LIMITED` and the remaining
  wait in `data.retry_after_seconds`.
- `AC-AUTH-011`: Given an outstanding code, when a new code is issued, then the previous challenge
  can no longer be consumed.
- `AC-AUTH-012`: Given any stored challenge or refresh credential, when the database is read, then
  no plaintext code or token value is present.

### REQ-AUTH-004: Login is phone plus password, with lockout

The system must authenticate active accounts by password and must not reveal whether a phone number
exists.

#### Acceptance criteria

- `AC-AUTH-013`: Given an `active` account and the correct password, when login is submitted, then
  the response is `200` with code `OK` and a token pair, and any previous lockout state is cleared.
- `AC-AUTH-014`: Given an unknown phone number or a wrong password, when login is submitted, then
  the response is `401` with code `UNAUTHORIZED` and the identical message
  `invalid phone number or password`.
- `AC-AUTH-015`: Given an account with the configured number of consecutive wrong passwords
  (default 5), when login is next attempted, then the response is `429` with code `RATE_LIMITED`
  until the configured lock duration (default 15 minutes) has elapsed.
- `AC-AUTH-016`: Given a `pending` account and the correct password, when login is submitted, then
  the response is `403` with code `FORBIDDEN` and the message `phone number is not verified`.
- `AC-AUTH-017`: Given a `suspended` account and the correct password, when login is submitted,
  then the response is `403` with code `FORBIDDEN` and no token is issued.

### REQ-AUTH-005: Tokens are issued and refreshed by rotation

The system must issue a short-lived access token and a long-lived refresh token, and must replace
both together whenever the refresh token is redeemed.

#### Acceptance criteria

- `AC-AUTH-018`: Given a successful verification or login, when the token data is inspected, then
  `expires_in` equals the access-token TTL (default 900 seconds) and the refresh token is opaque.
- `AC-AUTH-019`: Given a valid refresh token, when refresh is submitted, then a new pair is
  returned and the presented token is revoked and can never be redeemed again.
- `AC-AUTH-020`: Given a revoked, expired, or unknown refresh token, when refresh is submitted,
  then the response is `401` with code `UNAUTHORIZED` and no new pair is issued.
- `AC-AUTH-021`: Given an account that is not `active`, when its refresh token is submitted, then
  the response is `401` with code `UNAUTHORIZED`.

### REQ-AUTH-006: Sessions can be ended

The system must let an authenticated caller revoke one session or all sessions of the account.

#### Acceptance criteria

- `AC-AUTH-022`: Given an authenticated caller and a refresh token, when logout is submitted with
  that token, then that session is revoked and every other session of the account still works.
- `AC-AUTH-023`: Given an authenticated caller and no refresh token in the body, when logout is
  submitted, then every session of that account is revoked.
- `AC-AUTH-024`: Given an absent or invalid access token, when logout is submitted, then the
  response is `401` with code `UNAUTHORIZED` and no session is revoked.

### REQ-AUTH-007: The authenticated principal can read its profile and reach protected routes

The system must require a valid access token for profile and business endpoints and must resolve
the caller from that token.

#### Acceptance criteria

- `AC-AUTH-025`: Given a valid access token, when `GET /auth/me` is requested, then the caller's
  own profile is returned with code `OK` and no credential fields.
- `AC-AUTH-026`: Given no access token or an invalid one, when `/auth/me`, `/users*`, or
  `/payments*` is requested, then the response is `401` with code `UNAUTHORIZED`.
- `AC-AUTH-027`: Given a valid access token for an account that no longer exists, when
  `GET /auth/me` is requested, then the response is `401` with code `UNAUTHORIZED`.

### REQ-AUTH-008: Code delivery is pluggable and never leaks in production

The system must deliver codes through a replaceable channel and must not expose codes outside
development.

#### Acceptance criteria

- `AC-AUTH-028`: Given a non-production environment with dev exposure enabled, when registration
  succeeds, then `data.dev_otp` contains the delivered code.
- `AC-AUTH-029`: Given a delivery provider that fails, when registration is submitted, then the
  response is `502` with code `PROVIDER_UNAVAILABLE` and the pending account remains.
- `AC-AUTH-030`: Given a production environment, when registration succeeds, then `data.dev_otp`
  is absent regardless of configuration.

## Contract Commitments

| Requirement | Observable commitment | Contract operation |
|---|---|---|
| `REQ-AUTH-001` | Two-step registration with `202`/`201` and `CONFLICT` on an active number | `API-AUTH-001`, `API-AUTH-002` |
| `REQ-AUTH-002` | Canonical E.164 identity; one account per number | `API-AUTH-001`, `API-AUTH-002`, `API-AUTH-004` |
| `REQ-AUTH-003` | `422`/`429` failures, `retry_after_seconds` hint, single outstanding code | `API-AUTH-002`, `API-AUTH-003` |
| `REQ-AUTH-004` | `401` generic failure, `403` for non-active, `429` when locked | `API-AUTH-004` |
| `REQ-AUTH-005` | `token` object with `access_token`, `refresh_token`, `token_type`, `expires_in` | `API-AUTH-002`, `API-AUTH-004`, `API-AUTH-005` |
| `REQ-AUTH-006` | Logout revokes one or all sessions, authenticated | `API-AUTH-006` |
| `REQ-AUTH-007` | `Bearer` authorization required on profile and business routes | `API-AUTH-006`, `API-AUTH-007`, `API-AUTH-008` |
| `REQ-AUTH-008` | Optional `dev_otp`, `502` on provider failure | `API-AUTH-001`, `API-AUTH-003` |

## State and Operation Matrix

| Current state | Operation | Result | Allowed |
|---|---|---|---:|
| none | `POST /auth/register` | account `pending` + code | Yes |
| `pending` | `POST /auth/register` | details replaced + new code | Yes |
| `pending` | `POST /auth/register/verify` (valid code) | account `active` + tokens | Yes |
| `pending` | `POST /auth/login` | `403 FORBIDDEN` | No |
| `active` | `POST /auth/register` | `409 CONFLICT` | No |
| `active` | `POST /auth/register/verify` | `409 CONFLICT` | No |
| `active` | `POST /auth/login` (valid password) | token pair | Yes |
| `active` | `POST /auth/login` (wrong password × max) | lockout until `locked_until` | No |
| `active` | `POST /auth/refresh` | rotated pair | Yes |
| `suspended` | any auth operation | `403` (registration/verify) or no tokens | No |

## Failure Cases

| Condition | Expected behavior | Result code |
|---|---|---|
| Body fails validation (missing field, short password, bad email) | Rejected before the service is called | `400 INVALID_PAYLOAD` |
| Phone is not a supported mobile number | Rejected with a stable code, independent of the message | `400 INVALID_PHONE_NUMBER` |
| Phone already active | No state change | `409 PHONE_ALREADY_REGISTERED` |
| Email already used by another account | No state change | `409 EMAIL_ALREADY_REGISTERED` |
| Wrong password / unknown phone | Identical generic message | `401 UNAUTHORIZED` |
| Wrong or expired code | Generic message, no state change | `422 UNPROCESSABLE_ENTITY` |
| Code attempts exhausted, resend too soon, account locked | Throttled; resend includes `retry_after_seconds` | `429 RATE_LIMITED` |
| Missing/invalid/expired access token | Rejected by middleware before the handler | `401 UNAUTHORIZED` |
| Revoked/expired/unknown refresh token | No new pair issued | `401 UNAUTHORIZED` |
| SMS provider failure | Code stored but undelivered; caller may resend after the cooldown | `502 PROVIDER_UNAVAILABLE` |

## Authorization

- Registration, verification, resend, login, and refresh are public (no access token).
- Logout, `GET /auth/me`, all `/users*` endpoints, and all `/payments*` endpoints require a
  valid access token. Enforcement is server-side in `middleware.Auth`, before the handler.
- No endpoint of this feature authorizes by role. The `role` claim is carried but not enforced;
  role-based rules are a follow-up feature and must not be added without new requirements.
- Responses never include password hashes, OTP codes (outside dev), or refresh-token hashes.

## Data Integrity and Concurrency

- `users.phone` is unique; registration performs a lookup then create, and a duplicate-key result
  is reported as `409` rather than `500`.
- At most one unconsumed challenge exists per phone and purpose; issuing a code marks predecessors
  consumed, and verification is ordered newest-first.
- Refresh rotation updates the presented token and inserts its successor in one transaction, so a
  token is redeemed at most once even under concurrent requests.
- Refresh tokens and OTP codes are stored as SHA-256 hex digests only; the OTP log line is the only
  place a plaintext code exists, and only in the log provider.
- Verification is not wrapped in a transaction with token creation: the account becomes `active`
  even if token persistence fails, and the caller can log in afterwards.

## Accessibility

Not applicable to this backend feature; error messages are stable strings the client may localize.

## Scenarios

### SC-001: First-time customer registers and is signed in

**Given** phone `0812-3456-7890` has no account
**When** the customer registers with name and password, reads the code, and verifies it
**Then** the account is `active`, a token pair is returned, and `GET /auth/me` with the access
token returns the same phone in canonical form.

### SC-002: Customer returns from another device

**Given** an `active` account and three existing sessions
**When** the customer logs in on a fourth device and later logs out without supplying a refresh
token
**Then** all four refresh tokens are revoked and every refresh attempt returns `401`.

### SC-003: Wrong password five times

**Given** an `active` account
**When** login is submitted with a wrong password five times
**Then** the fifth response is `429 RATE_LIMITED`, and even the correct password is rejected with
`429` until `locked_until` passes.

### SC-004: Code never reaches the customer

**Given** the SMS provider fails during registration
**When** the register request completes
**Then** the response is `502 PROVIDER_UNAVAILABLE`, the account stays `pending`, and a resend
after the cooldown issues a new code.

## Blocking Open Questions

None. Every behavior-affecting decision (Q1–Q19) was resolved by the product owner on 2026-12-23.

| ID | Question | Controls | Requested reference/example | Owner | Status | Resolution |
|---|---|---|---|---|---|---|
| — | None | — | — | — | Closed | — |

## Requirement Coverage

| Requirement | Acceptance criteria | Source |
|---|---|---|
| `REQ-AUTH-001` | `AC-AUTH-001`–`AC-AUTH-004` | Decision Q1, Q9 |
| `REQ-AUTH-002` | `AC-AUTH-005`–`AC-AUTH-007`, `AC-AUTH-031` | Decision Q3; GitHub issue #1 |
| `REQ-AUTH-003` | `AC-AUTH-008`–`AC-AUTH-012` | Decision Q8, Q18 |
| `REQ-AUTH-004` | `AC-AUTH-013`–`AC-AUTH-017` | Decision Q1, Q12 |
| `REQ-AUTH-005` | `AC-AUTH-018`–`AC-AUTH-021` | Decision Q4, Q10, Q16 |
| `REQ-AUTH-006` | `AC-AUTH-022`–`AC-AUTH-024` | Decision Q10, Q16 |
| `REQ-AUTH-007` | `AC-AUTH-025`–`AC-AUTH-027` | Decision Q5, Q11 |
| `REQ-AUTH-008` | `AC-AUTH-028`–`AC-AUTH-030` | Decision Q7 |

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
- **Approved by**: Product owner (feature design interview)
- **Approved at**: 2026-12-23
