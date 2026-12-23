# Design: Phone-Number Registration and Login

- **Jira feature**: `WIFI-1`
- **Requirements**: [requirements.md](requirements.md)
- **API contract**: [api-contract.md](api-contract.md) — Required
- **Requirements revision**: 2
- **Contract revision**: 2
- **Requirements status**: Approved
- **Contract status**: Approved
- **Status**: Approved
- **Design revision**: 6

## Architecture References

- **ADR index**: [docs/adr](../../adr/README.md)
- **Diagram index**: [docs/diagram](../../diagram/README.md)
- **ADRs**: [0001 — Phone-number accounts with OTP-verified registration and JWT access tokens](../../adr/0001-phone-otp-auth-and-jwt-tokens.md),
  [0002 — Context-carried transaction seam for multi-repository writes](../../adr/0002-context-carried-transaction-seam.md)
- **Feature-local diagrams**: [Feature-Local Views](#feature-local-views) — registration/session sequence and account state model
- **Durable diagrams**: none promoted; the views below describe this feature's flow, not reusable service topology

## Architecture Decision Scan

| Topic | Existing authority | Decision location | Action |
|---|---|---|---|
| Public contract | [api-contract.md](api-contract.md) | contract | reuse |
| Persistence and ownership | Repository convention: each domain owns its tables; `internal/server/migration` is the entity registry | [ADR 0001](../../adr/0001-phone-otp-auth-and-jwt-tokens.md) (Postgres over Redis) | reuse |
| State and lifecycle | None (no auth existed) | requirements + feature-local state diagram | create |
| Concurrency and idempotency | No prior token/session concurrency | design (rotation transaction, attempt counters) | local |
| Multi-repository atomicity | No transaction seam existed; every statement ran alone | [ADR 0002](../../adr/0002-context-carried-transaction-seam.md) | create |
| Dependency direction | `payment` → `user` service precedent | design (`auth` → `user` repository) | reuse pattern |
| Password hashing | `user` service uses bcrypt | design | reuse |
| Envelope and result codes | `internal/pkg/response`, `internal/common/enum` | design | reuse |

## Visual Architecture Check

| Trigger | Present? | Required view |
|---|---:|---|
| Domain/service boundary | Yes | boundary/context |
| Actor or external-system interaction | Yes | context/sequence (SMS channel) |
| Multi-component request/event flow | Yes | sequence |
| Lifecycle or state transition | Yes | state |
| Entity relationship | Yes | ERD (inline in Persistence) |
| Concurrency, retry, or failure flow | Yes | sequence notes on rotation |
| Dependency direction or runtime topology | Yes | boundary |

## Feature-Local Views

Registration and verification, including the pluggable delivery channel:

```mermaid
sequenceDiagram
  participant Client
  participant API as auth.handler
  participant Svc as auth.service
  participant Users as user.repository
  participant Auth as auth.repository
  participant Channel as sms.Sender

  Client->>API: POST /auth/register {name, phone, password}
  API->>Svc: Register
  Svc->>Svc: normalize phone to E.164
  Svc->>Users: GetByPhone
  alt no account
    Svc->>Users: Create (pending)
  else pending account
    Svc->>Users: Update (replace profile/password)
  else active account
    Svc-->>API: 409 CONFLICT
  end
  Svc->>Auth: LatestOTPChallenge (cooldown gate)
  Svc->>Auth: InvalidateOTPChallenges + CreateOTPChallenge (hash only)
  Svc->>Channel: Send(phone, code)
  Svc-->>Client: 202 {phone, otp_expires_in, dev_otp?}

  Client->>API: POST /auth/register/verify {phone, otp}
  API->>Svc: VerifyRegistration
  Svc->>Auth: LatestOTPChallenge
  Svc->>Svc: hash+compare, attempt budget, expiry
  Svc->>Auth: ConsumeOTPChallenge
  Svc->>Users: Update status=active
  Svc->>Auth: CreateRefreshToken(hash)
  Svc-->>Client: 201 {user, token}
```

Session lifecycle, including rotation:

```mermaid
sequenceDiagram
  participant Client
  participant MW as middleware.Auth
  participant Svc as auth.service
  participant Auth as auth.repository

  Client->>MW: GET /auth/me (Bearer access)
  MW->>MW: verify HS256, issuer, expiry → Principal{id, role}
  MW->>Svc: Me(userID)
  Svc-->>Client: 200 user

  Client->>Svc: POST /auth/refresh {refresh_token}
  Svc->>Auth: GetRefreshTokenByHash(sha256)
  alt revoked, expired, unknown, or account not active
    Svc-->>Client: 401 UNAUTHORIZED
  else valid
    Svc->>Auth: RotateRefreshToken(current, next) [tx]
    Svc-->>Client: 200 {user, token}
  end
```

Account status:

```mermaid
stateDiagram-v2
  [*] --> pending: register
  pending --> pending: register again (replaces code)
  pending --> active: verify correct code
  active --> active: login / refresh / logout
  pending --> suspended: operator action (out of scope)
  active --> suspended: operator action (out of scope)
```

## Repository Alignment

- **Domain anatomy** mirrors `internal/application/user/`: `entity`, `dto`, `repository`,
  `service`, `handler`, `module.go`, each with `*_test.go`.
- **Composition**: `auth.Module` is added to `internal/server/api/providers.go`;
  `infrastructure.NewJWTManager` and `infrastructure.NewSMSSender` read `config.Auth` in the
  composition root, consistent with how database/redis/rabbitmq constructors consume config.
- **Params bundle**: repositories take `params.Params` and `*zap.Logger`, and call
  `db.WithContext(ctx)` so `requestId` propagates.
- **Envelope**: handlers only call `response.Send`/`response.Render`; no `c.JSON`.
- **Errors**: services return `*response.AppError` constructors only.
- **Registration**: `auth` entities are added to `internal/server/migration` `entities()` and
  `ListTableEntity()`.
- **Config**: new knobs live in `config.AuthConfig` (Viper defaults + env binding), never
  `os.Getenv`.
- **User domain**: keeps `repo`/`service` for profile operations; its HTTP surface loses account
  creation and password change so credentials have one owner.

## Proposed Design

### Domain Model

- **`user.entity.User`** (existing, extended) — account aggregate. Gains `Phone` (unique among
  non-deleted accounts, E.164), `Role` (`customer|admin`), `Status` (`pending|active|suspended`),
  `FailedLoginAttempts`, and `LockedUntil`; `Email` becomes `*string` (optional, unique across every
  row, including soft-deleted ones). Password stays bcrypt-hashed.
- **`auth.entity.OTPChallenge`** — one issued code: `Phone`, `Purpose` (`register`), `CodeHash`
  (SHA-256 hex), `Attempts`, `ExpiresAt`, `ConsumedAt`, `CreatedAt`.
- **`auth.entity.RefreshToken`** — one session credential: `UserID`, `TokenHash` (SHA-256 hex,
  unique), `ExpiresAt`, `RevokedAt`, `ReplacedByHash`, `CreatedAt`.
- **`jwt.Manager`** — value object that signs/verifies HS256 access tokens and exposes `AccessTTL`.
- **`sms.Sender`** — delivery port; `sms.LogSender` is the shipped adapter.
- **Credential ownership** — password changes live only in the auth domain. The `user` service
  method is retained for internal reuse, but no HTTP or gRPC operation exposes it, so bcrypt
  verification exists in one transport path (ADR 0001).
- **`phone.Normalize`** — pure function mapping accepted Indonesian formats to E.164.

### Application Operations

| Contract operation | Internal operation | Input | Result | Requirements |
|---|---|---|---|---|
| `API-AUTH-001` | `authService.Register` / `issueChallenge` | `RegisterRequest` | `RegisterResponse` | `REQ-AUTH-001`, `REQ-AUTH-002`, `REQ-AUTH-008` |
| `API-AUTH-002` | `authService.VerifyRegistration` / `buildTokens` | `VerifyRegistrationRequest` | `AuthResponse` | `REQ-AUTH-001`, `REQ-AUTH-003`, `REQ-AUTH-005` |
| `API-AUTH-003` | `authService.ResendRegistrationOTP` / `issueChallenge` | `ResendOTPRequest` | `RegisterResponse` | `REQ-AUTH-003`, `REQ-AUTH-008` |
| `API-AUTH-004` | `authService.Login` / `recordFailedLogin` | `LoginRequest` | `AuthResponse` | `REQ-AUTH-004`, `REQ-AUTH-005` |
| `API-AUTH-005` | `authService.Refresh` | `RefreshRequest` | `AuthResponse` | `REQ-AUTH-005` |
| `API-AUTH-006` | `authService.Logout` | `LogoutRequest` + principal | `nil` | `REQ-AUTH-006` |
| `API-AUTH-007` | `authService.Me` | principal id | `UserResponse` | `REQ-AUTH-007` |
| `API-AUTH-008` | `middleware.Auth` on protected route group | `Authorization` header | `reqctx.Principal` | `REQ-AUTH-007` |

### Persistence

Entity relationship (feature-local ERD):

```mermaid
erDiagram
  users ||--o{ refresh_tokens : owns
  users ||--o{ otp_challenges : "challenged by phone"
  users {
    uint id PK
    string name
    string phone UK
    string email UK "nullable"
    string password
    string role
    string status
    int failed_login_attempts
    timestamp locked_until
  }
  refresh_tokens {
    uint id PK
    uint user_id FK
    string token_hash UK
    timestamp expires_at
    timestamp revoked_at
    string replaced_by_hash
  }
  otp_challenges {
    uint id PK
    string phone
    string purpose
    string code_hash
    int attempts
    timestamp expires_at
    timestamp consumed_at
  }
```

- `users.phone` carries a unique index partial on `deleted_at IS NULL`, so a soft-deleted account
  keeps its row for history without reserving the number. `users.email` stays unconditionally
  unique: the address remains reserved even while the owning row is soft-deleted. A nullable
  `email` relies on the database allowing several `NULL` values, so accounts without email
  coexist.
- `otp_challenges` indexes `phone`; the newest unconsumed row for `(phone, purpose)` is the only
  valid challenge.
- `refresh_tokens.token_hash` is unique; `user_id` is indexed for all-session revocation.
- Rotation runs inside one GORM transaction (`RotateRefreshToken`), updating the presented row
  conditioned on `revoked_at IS NULL` and inserting the successor.
- Migration: entities are registered in `internal/server/migration`; Atlas migration generation is
  deferred because the repository has no baseline migration and no reachable database in this
  environment. Development boots use `database.sync: true` auto-migration.

### Contract Implementation Map

| Contract operation | Handler/endpoint | Application operation | Middleware/auth | Verification |
|---|---|---|---|---|
| `API-AUTH-001` | `AuthHandler.Register` → `POST /auth/register` | `authService.Register` | public | `TestRegister_*` |
| `API-AUTH-002` | `AuthHandler.VerifyRegistration` → `POST /auth/register/verify` | `authService.VerifyRegistration` | public | `TestVerifyRegistration_*` |
| `API-AUTH-003` | `AuthHandler.ResendRegistrationOTP` → `POST /auth/register/resend-otp` | `authService.ResendRegistrationOTP` | public | `TestAuthIntegration_ResendWithinCooldownIsRateLimited` |
| `API-AUTH-004` | `AuthHandler.Login` → `POST /auth/login` | `authService.Login` | public | `TestLogin_*` |
| `API-AUTH-005` | `AuthHandler.Refresh` → `POST /auth/refresh` | `authService.Refresh` | public | `TestRefresh_*` |
| `API-AUTH-006` | `AuthHandler.Logout` → `POST /auth/logout` | `authService.Logout` | `middleware.Auth` | `TestLogout_*` |
| `API-AUTH-007` | `AuthHandler.Me` → `GET /auth/me` | `authService.Me` | `middleware.Auth` | `TestMe_*` |
| `API-AUTH-008` | `Server.SetupRoutes` protected group | — | `middleware.Auth` | `TestAuth_*`, `TestAuthIntegration_RegisterVerifyLoginMe` |

### Failure Handling

| Failure | Application error | Client-visible result |
|---|---|---|
| Invalid phone format on registration / verification / resend | `NewInvalidPhoneNumberException("invalid phone number")` | `400 INVALID_PHONE_NUMBER` |
| Invalid phone format on login | `NewUnauthorizedException("invalid phone number or password")` — never `400`, so a malformed number cannot be used to probe which numbers exist | `401 UNAUTHORIZED` |
| Active phone, or a duplicate-key on create with a live phone owner | `NewPhoneAlreadyRegisteredException(...)` | `409 PHONE_ALREADY_REGISTERED` |
| Taken email by any row, including a soft-deleted account (pre-check, duplicate-key on create, duplicate-key on update) | `NewEmailAlreadyRegisteredException(...)` | `409 EMAIL_ALREADY_REGISTERED` |
| Suspended account | `NewForbiddenException("account is suspended")` | `403 FORBIDDEN` |
| Unverified account at login | `NewForbiddenException("phone number is not verified")` | `403 FORBIDDEN` |
| Wrong credential / unknown phone | `NewUnauthorizedException("invalid phone number or password")` | `401 UNAUTHORIZED` |
| Wrong/expired/missing challenge | `NewUnprocessableException("invalid or expired verification code")` | `422 UNPROCESSABLE_ENTITY` |
| Attempts exhausted, cooldown, lockout | `NewRateLimitedException(...)` (+`retry_after_seconds` for cooldown) | `429 RATE_LIMITED` |
| Delivery failure | `NewProviderUnavailableException("failed to send verification code")` | `502 PROVIDER_UNAVAILABLE` |
| Revoked/expired/unknown refresh | `NewUnauthorizedException("session is no longer valid")` | `401 UNAUTHORIZED` |
| Missing/invalid access token | `NewUnauthorizedException("authentication required")` in middleware | `401 UNAUTHORIZED` |
| Repository/database failure | `NewInternalServerException(...).WithCause(err)` | `500 INTERNAL_ERROR` |

### Concurrency and Idempotency

- Registration and resend wrap their writes in `db.Transactor` (ADR 0002): the account write and the
  challenge insert commit together, and the cooldown is re-checked inside that transaction, so the
  loser of two simultaneous requests rolls its own account write back.
- Resend takes a write lock on the account row (`LockByPhone`, `SELECT … FOR UPDATE`) before the
  cooldown re-check, so two resends for the same phone serialize: the loser sees the winner's
  challenge and is throttled instead of minting a second live code. The lock is a Postgres behavior;
  the SQLite suite proves the re-check ordering, not cross-connection locking.
- Refresh rotation is transactional and conditional on `revoked_at IS NULL` **and** on the update
  affecting exactly one row; a lost race stores no successor and yields `401`. Verified by racing
  eight callers against the same unredeemed token at the repository level — removing the row-count
  check makes every caller win.
- OTP attempts increment with `UPDATE ... SET attempts = attempts + 1` before the comparison result
  is returned, so a parallel burst still consumes the budget.
- Cooldown is computed from the newest outstanding challenge's `created_at`; the resend path takes
  the account row lock before re-checking it, so a concurrent pair cannot both mint a code (see
  the resend bullet above).
- `users.phone` uniqueness among live rows is the final guard against duplicate registration;
  `users.email` guards every row. `gorm.ErrDuplicatedKey` (translation enabled in `db.Setup`) is
  mapped to `409`; a create collision is disambiguated after the transaction rolls back (a failed
  `INSERT` aborts the Postgres transaction), by checking whether a live phone owns the number —
  if not, the collision is the email, which the soft-delete-scoped pre-check cannot see.
- Logout is idempotent; registration and refresh are intentionally not.

### Security and Authorization

- Passwords: bcrypt via `bcrypt.DefaultCost`; 8–72 character input bound.
- OTP and refresh secrets: SHA-256 hex digests only; no plaintext at rest.
- Access token: HS256, issuer-pinned, expiry-required; algorithm confusion rejected by
  `WithValidMethods` plus an explicit `SigningMethodHS256` check.
- `auth.jwt_secret` defaults to a placeholder for development only; `Config.Validate` refuses to
  boot in production with that placeholder.
- Dev OTP exposure requires both a non-production environment and `auth.expose_dev_otp`; production
  never returns it.
- Login responses are identical for unknown phone and wrong password to prevent enumeration.
- No role enforcement yet; the claim is carried but unused. Adding role rules requires new
  requirements.
- `middleware.Auth` is mounted only on the protected group; health and Swagger stay public.

### Observability

- Existing per-request `requestId` envelope and error logging apply unchanged.
- `sms.LogSender` logs the destination and message (including the code) at info level — the only
  place a plaintext code exists, and only with the log provider.
- Refresh revocation, OTP attempt increments, and failed session writes log at warn with user id
  and request id; no token or code values are logged at warn/error.
- No new metrics; login/refresh failures are observable through the standard error log fields.

## Requirement Traceability

| Requirement | Contract operation | Design component | Verification level |
|---|---|---|---|
| `REQ-AUTH-001` | `API-AUTH-001`, `API-AUTH-002` | `authService.Register`, `VerifyRegistration`; `user.entity.User.Status` | unit + integration |
| `REQ-AUTH-002` | `API-AUTH-001`, `API-AUTH-002`, `API-AUTH-004` | `phone.Normalize`; `users.phone` unique index | unit + integration |
| `REQ-AUTH-003` | `API-AUTH-002`, `API-AUTH-003` | `OTPChallenge`; `IncrementOTPAttempts`, `InvalidateOTPChallenges` | unit + integration |
| `REQ-AUTH-004` | `API-AUTH-004` | `authService.Login`, `recordFailedLogin` | unit + integration |
| `REQ-AUTH-005` | `API-AUTH-002`, `API-AUTH-004`, `API-AUTH-005` | `buildTokens`, `RotateRefreshToken`, `jwt.Manager` | unit + integration |
| `REQ-AUTH-006` | `API-AUTH-006` | `authService.Logout`, `RevokeRefreshToken`, `RevokeUserRefreshTokens` | unit + integration |
| `REQ-AUTH-007` | `API-AUTH-006`, `API-AUTH-007`, `API-AUTH-008` | `authService.Me`, `middleware.Auth`, `reqctx.Principal` | unit + integration |
| `REQ-AUTH-008` | `API-AUTH-001`, `API-AUTH-003` | `sms.Sender`, `sms.LogSender`, `Config.Auth.ExposeDevOTP` | unit + integration |

## Acceptance Verification Map

| Acceptance criterion | Verification method | Planned evidence |
|---|---|---|
| `AC-AUTH-001` | integration | `TestAuthIntegration_RegisterVerifyLoginMe` |
| `AC-AUTH-002` | integration | `TestAuthIntegration_RegisterVerifyLoginMe` |
| `AC-AUTH-003` | unit + integration | `TestRegister_RejectsActivePhone`, `TestAuthIntegration_DuplicateRegistrationConflicts` |
| `AC-AUTH-004` | unit | `TestRegister_ReusesPendingAccount` |
| `AC-AUTH-005` | unit | `TestNormalize`, `TestLogin_SuccessIssuesTokens` |
| `AC-AUTH-006` | unit | `TestNormalize_Invalid`, `TestRegister_InvalidPhone` |
| `AC-AUTH-007` | unit | `TestRegister_RejectsActivePhone` |
| `AC-AUTH-008` | unit | `TestVerifyRegistration_ExpiredCode` |
| `AC-AUTH-009` | unit | `TestVerifyRegistration_AttemptsExhausted` |
| `AC-AUTH-010` | unit + integration | `TestRegister_EnforcesResendCooldown`, `TestAuthIntegration_ResendWithinCooldownIsRateLimited` |
| `AC-AUTH-011` | unit + repository | `TestOTPChallenge_InvalidateSupersedesOutstanding` |
| `AC-AUTH-012` | unit + repository | `TestRegister_CreatesPendingAccountAndSendsCode` (hash assertion) |
| `AC-AUTH-013` | unit | `TestLogin_SuccessIssuesTokens` |
| `AC-AUTH-014` | unit | `TestLogin_UnknownPhone`, `TestLogin_WrongPasswordCountsAttempt` |
| `AC-AUTH-015` | unit + integration | `TestLogin_LocksAccountAtThreshold`, `TestAuthIntegration_LoginLockout` |
| `AC-AUTH-016` | unit | `TestLogin_RejectsUnverifiedAccount` |
| `AC-AUTH-017` | unit | `TestLogin_RejectsSuspendedAccount` |
| `AC-AUTH-018` | unit | `TestVerifyRegistration_ActivatesAccountAndIssuesTokens` |
| `AC-AUTH-019` | repository + integration | `TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor` (guard), `TestRefresh_ConcurrentRotationYieldsOneSession`, `TestAuthIntegration_RefreshRotationAndLogout` |
| `AC-AUTH-020` | unit + integration | `TestRefresh_RejectsRevokedToken`, `TestRefresh_RejectsUnknownToken` |
| `AC-AUTH-021` | unit | `TestRefresh_RejectsInactiveAccount` |
| `AC-AUTH-022` | unit | `TestLogout_RevokesSingleToken` |
| `AC-AUTH-023` | unit | `TestLogout_RevokesEverySessionWithoutToken` |
| `AC-AUTH-024` | handler | `TestLogout_RequiresPrincipal` |
| `AC-AUTH-025` | handler + integration | `TestMe_OK`, `TestAuthIntegration_RegisterVerifyLoginMe` |
| `AC-AUTH-026` | middleware + integration | `TestAuth_RejectsMissingHeader`, `TestAuth_RejectsInvalidToken` |
| `AC-AUTH-027` | unit | `TestMe_AccountGone` |
| `AC-AUTH-028` | unit + integration | `TestRegister_CreatesPendingAccountAndSendsCode` |
| `AC-AUTH-029` | unit | `TestRegister_ProviderFailureIsReported` |
| `AC-AUTH-030` | unit | `TestRegister_HidesDevOTPInProduction` |

## Verification Strategy

- **Unit**: phone normalization, JWT sign/parse/reject, service rules with mocked repositories,
  handler envelopes with a mocked service, middleware authorization, repository lifecycle against
  in-memory SQLite.
- **Integration**: real repositories + service + handler over SQLite for registration, verification,
  login, lockout, refresh rotation, logout, and protected-route access.
- **Runtime**: `make build`, `make vet`/`make lint`, `make swagger-gen`, and Swagger inspection of
  the seven auth paths plus the `BearerAuth` security definition; the API booted against Postgres
  with `database.sync: false` and the full auth flow exercised over HTTP.
- **Database-specific**: `TEST_POSTGRES_DSN` moves the whole harness (repositories and the
  integration suite) onto PostgreSQL, where row locks and the partial unique index exist at all;
  unset keeps every test on in-memory SQLite. On that path the schema comes from the committed
  migrations rather than `AutoMigrate`, so the suite also checks them. `testutil.PinSQLitePool`
  pins the pool to one connection only where SQLite needs it, so the same tests can race on
  PostgreSQL. `make test-integration-pg` runs it locally, and the CI `migrate` job — which owns the
  only migrated PostgreSQL — runs the whole suite, not one test.

## Risks and Tradeoffs

- The first Atlas migration is committed (`migrations/20261223004546_init_schema.*`) and the API
  boots on it with `database.sync: false`. The CI `migrate` job applies the committed migrations to
  an empty PostgreSQL, asserts `Pending: 0`, regenerates an Atlas diff from the registered entities
  and fails unless it is empty, round-trips the down migration, then runs the Postgres-only row-lock
  test. An entity change without a matching migration therefore no longer lands silently, and the
  rollback path is exercised.
- `sms.LogSender` is the only provider; production must register a real `sms.Sender` before launch
  or codes reach only the log.
- gRPC `CreateUser` and `UpdateUserPassword` fall through to `Unimplemented` because `protoc` is
  unavailable to regenerate the stubs; the proto still declares them (ADR 0001).
- **Concurrent register is closed.** The cooldown gate runs before any write, and the account write
  plus the challenge insert share one transaction with the cooldown re-checked inside it (ADR 0002).
  A simultaneous pair cannot both apply: the loser's `429` rolls its own write back, leaving the
  winner's profile intact. Verified by driving the pre-check and the in-transaction check to
  disagree — removing the transaction makes both rollback tests fail.
- **Delivery runs outside the transaction.** On provider failure a code is stored but unsent; that is
  the approved outcome (`502`, pending account and challenge intact, resend available after the
  cooldown), not a leak.
- **The transaction seam is implicit.** Whether a repository call joins a transaction depends on the
  context it receives. Mitigated by convention (`CLAUDE.md`, `golang-ddd-domain` skill) and by
  keeping transaction bodies small; the tradeoff is recorded in ADR 0002.
- **Deleting an account releases its phone but not its email.** The row is soft-deleted and kept
  for history, while the partial phone index (`deleted_at IS NULL`) lets a new registration claim
  the number; the OTP step proves ownership again before the new account activates. The email
  remains reserved by the unconditional unique index (`AC-AUTH-031` still holds literally), so the
  same number must register with a different address: a re-registration with the old email returns
  `409 EMAIL_ALREADY_REGISTERED`, not a phone conflict. Freeing the address needs a hard delete.
  Deleting does not remove `otp_challenges` or `refresh_tokens` rows either: refresh and `/auth/me`
  reject the deleted principal because lookups are soft-delete scoped, and an outstanding
  registration code can throttle a re-registration for at most its remaining cooldown (default
  60 s). The rule needs a partial index, so the service refuses `database.driver: mysql` at boot
  (`NewDatabases`) rather than silently keeping the number reserved; the generic migration tooling
  still supports MySQL.
- Account lockout is a denial-of-service surface for a known phone number until per-IP limiting is
  added (needs Redis to be guaranteed).
- **Concurrent resends are closed** by the account row lock plus the in-transaction cooldown
  re-check (ADR 0002): one code is minted, the rest get `429`. Verified on Postgres via
  `TestResend_ConcurrentCallsMintOneCodePostgres` (`TEST_POSTGRES_DSN`), which fails with six
  successes and six live challenges when `LockByPhone` is removed. The CI `migrate` job runs it
  against PostgreSQL; the SQLite suite still covers the re-check ordering locally.
- Verification activation is not atomic with token creation; a failure means the customer logs in
  again rather than retrying verification.

## Blocking Design Questions

None. Remaining choices (rotating refresh tokens, DB-backed state, `auth` domain placement, log
sender) were approved in the feature interview and recorded in ADR 0001.

| ID | Question | Controls | Requested reference/example | Owner | Status | Resolution |
|---|---|---|---|---|---|---|
| — | None | — | — | — | Closed | — |

## Approval

- [x] Requirements are Approved and identified by revision.
- [x] Architecture Decision Scan is complete.
- [x] Visual Architecture Check is complete.
- [x] Required ADRs are Accepted (ADR 0001).
- [x] Applicable API contract is Approved and revision-pinned above.
- [x] Every triggered visual concern has a meaningful feature-local view.
- [x] Required durable diagrams: none; no reusable topology change beyond ADR 0001.
- [x] Every requirement maps to one design component.
- [x] Every acceptance criterion has a verification method.
- [x] Public contracts, migrations, failures, security, and concurrency are addressed.
- [x] Blocking Design Questions is `None`.
- [x] No new observable behavior exists only in design.
- **Approved by**: Product owner (feature design interview)
- **Approved at**: 2026-12-23
