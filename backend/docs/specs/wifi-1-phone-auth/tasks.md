# Tasks: Phone-Number Registration and Login

- **Jira feature**: `WIFI-1`
- **Requirements**: [requirements.md](requirements.md)
- **API contract**: [api-contract.md](api-contract.md) — Required
- **Design**: [design.md](design.md)
- **Requirements revision**: 2
- **Contract revision**: 2
- **Design revision**: 6
- **Requirements status**: Approved
- **Contract status**: Approved
- **Design status**: Approved
- **Status**: Completed
- **Tracker**: GitHub Issues [#2](#2)–[#14](#14) (closed records); [#16](#16) is the
  test-harness follow-up `T-014` and [#18](#18) its `T-015` follow-up; [#1](#1) closed by `T-012`

## Execution Rules

- Implement only the requirement and acceptance IDs assigned to the task.
- Stop when requirements, design, ADRs, diagrams, or existing contracts contradict.
- One acceptance criterion has exactly one primary evidence owner; supporting tasks name it.
- Required verification is never optional.
- A task is complete only after recording actual verification evidence.

## Coverage

### Tracker note

The tracker is GitHub Issues (there is no Jira project). Every task now names its issue:
`T-001`–`T-011` → [#2](#2)–[#12](#12), created as historical records and closed as completed,
because the work already landed on `main`. Each issue body links back here, lists the task's
requirements and acceptance criteria, and names the commit that delivered it.

Issue [#1](#1) was the client-side blocker this spec had to close: the client could not
distinguish the two `409 CONFLICT` causes on `POST /auth/register`, nor invalid-phone from body
validation on `400 INVALID_PAYLOAD`, without reading `message` — which this contract forbids.
It is closed by `T-012` (`eec2d4a`).

`T-013` → [#14](#14) and `T-014` → [#16](#16) were opened after the feature completed: both are
follow-ups discovered while running the finished loop (`T-013` the deferred half of `T-009`,
`T-014` the test harness that could not observe the behaviour `T-013` proved).

| Acceptance criterion | Contract operation | Evidence owner | Jira task | Verification | Evidence record |
|---|---|---|---|---|---|
| `AC-AUTH-001` | `API-AUTH-001` | `T-006` | #7 | `TestAuthIntegration_RegisterVerifyLoginMe` | [E-07](#evidence-log) |
| `AC-AUTH-002` | `API-AUTH-002` | `T-006` | #7 | `TestAuthIntegration_RegisterVerifyLoginMe` | [E-07](#evidence-log) |
| `AC-AUTH-003` | `API-AUTH-001` | `T-012` | #13 | `TestRegister_RejectsActivePhone` (`E-01`), `TestAuthIntegration_DuplicateRegistrationConflicts` (`E-01`), `TestAuthIntegration_FailureCodesAreDisambiguated` (`E-12`) | [E-01](#evidence-log), [E-07](#evidence-log), [E-12](#evidence-log) |
| `AC-AUTH-004` | `API-AUTH-001` | `T-003` | #4 | `TestRegister_ReusesPendingAccount` (`E-01`), `TestRegister_PendingAccountKeepsOwnEmail` (`E-01`), `TestAuthIntegration_PendingAccountResubmitsOwnEmail` (`E-01`), `TestRegister_ConcurrentWinnerRollsBackProfileUpdate` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-005` | `API-AUTH-001`, `API-AUTH-004` | `T-001` | #2 | `TestNormalize` | [E-03](#evidence-log) |
| `AC-AUTH-006` | `API-AUTH-001` | `T-012` | #13 | `TestRegister_InvalidPhone` (`E-01`), `TestNormalize_Invalid` (`E-01`), `TestAuthIntegration_FailureCodesAreDisambiguated` (`E-12`) | [E-01](#evidence-log), [E-03](#evidence-log), [E-07](#evidence-log), [E-12](#evidence-log) |
| `AC-AUTH-007` | `API-AUTH-001` | `T-012` | #13 | `TestRegister_DuplicateDifferentFormatConflicts` (`E-01`), `TestAuthIntegration_FailureCodesAreDisambiguated` (`E-12`), `TestUserRepository_SoftDeleteFreesPhoneButKeepsEmail` (`E-13`), `TestAuthIntegration_DeletedAccountFreesPhoneButKeepsEmail` (`E-13`) | [E-01](#evidence-log), [E-07](#evidence-log), [E-12](#evidence-log), [E-13](#evidence-log) |
| `AC-AUTH-008` | `API-AUTH-002` | `T-003` | #4 | `TestVerifyRegistration_ExpiredCode` | [E-01](#evidence-log) |
| `AC-AUTH-009` | `API-AUTH-002` | `T-003` | #4 | `TestVerifyRegistration_AttemptsExhausted`, `TestVerifyRegistration_WrongCode` | [E-01](#evidence-log) |
| `AC-AUTH-010` | `API-AUTH-001`, `API-AUTH-003` | `T-003` | #4 | `TestRegister_EnforcesResendCooldown` (`E-01`), `TestRegister_CooldownRejectsBeforeMutating` (`E-01`), `TestAuthIntegration_ResendWithinCooldownIsRateLimited` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-011` | `API-AUTH-003` | `T-002` | #3 | `TestOTPChallenge_InvalidateSupersedesOutstanding`, `TestOTPChallenge_LatestWins` | [E-01](#evidence-log) |
| `AC-AUTH-012` | `API-AUTH-001` | `T-003` | #4 | `TestRegister_CreatesPendingAccountAndSendsCode`, `TestRefresh_PersistsOnlyTokenHash` | [E-01](#evidence-log) |
| `AC-AUTH-013` | `API-AUTH-004` | `T-003` | #4 | `TestLogin_SuccessIssuesTokens`, `TestLogin_ClearsLockoutOnSuccess` | [E-01](#evidence-log) |
| `AC-AUTH-014` | `API-AUTH-004` | `T-003` | #4 | `TestLogin_UnknownPhone`, `TestLogin_WrongPasswordCountsAttempt`, `TestLogin_FailureMessagesAreIdentical` | [E-01](#evidence-log) |
| `AC-AUTH-015` | `API-AUTH-004` | `T-006` | #7 | `TestLogin_LocksAccountAtThreshold` (`E-01`), `TestAuthIntegration_LoginLockout` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-016` | `API-AUTH-004` | `T-003` | #4 | `TestLogin_RejectsUnverifiedAccount` | [E-01](#evidence-log) |
| `AC-AUTH-017` | `API-AUTH-004` | `T-003` | #4 | `TestLogin_RejectsSuspendedAccount` | [E-01](#evidence-log) |
| `AC-AUTH-018` | `API-AUTH-002`, `API-AUTH-004` | `T-003` | #4 | `TestVerifyRegistration_ActivatesAccountAndIssuesTokens` | [E-01](#evidence-log) |
| `AC-AUTH-019` | `API-AUTH-005` | `T-006` | #7 | `TestAuthIntegration_RefreshRotationAndLogout` (`E-01`), `TestRefreshToken_RotationIsSingleUse` (`E-01`), `TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor` (`E-01`), `TestRefresh_ConcurrentRotationYieldsOneSession` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-020` | `API-AUTH-005` | `T-006` | #7 | `TestRefresh_RejectsRevokedToken` (`E-01`), `TestRefresh_RejectsUnknownToken` (`E-01`), `TestRefresh_RejectsExpiredToken` (`E-01`), `TestAuthIntegration_RefreshRotationAndLogout` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-021` | `API-AUTH-005` | `T-003` | #4 | `TestRefresh_RejectsInactiveAccount` | [E-01](#evidence-log) |
| `AC-AUTH-022` | `API-AUTH-006` | `T-003` | #4 | `TestLogout_RevokesSingleToken` | [E-01](#evidence-log) |
| `AC-AUTH-023` | `API-AUTH-006` | `T-003` | #4 | `TestLogout_RevokesEverySessionWithoutToken` | [E-01](#evidence-log) |
| `AC-AUTH-024` | `API-AUTH-006` | `T-003` | #4 | `TestLogout_RequiresPrincipal` | [E-01](#evidence-log) |
| `AC-AUTH-025` | `API-AUTH-007` | `T-006` | #7 | `TestMe_OK` (`E-01`), `TestAuthIntegration_RegisterVerifyLoginMe` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-026` | `API-AUTH-008` | `T-006` | #7 | `TestProtectedRoutesRejectAnonymous` (`E-04`), `TestProtectedRoutesAllowAuthenticatedCaller` (`E-04`), `TestAuth_RejectsMissingHeader` (`E-04`) | [E-04](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-027` | `API-AUTH-007` | `T-003` | #4 | `TestMe_AccountGone` | [E-01](#evidence-log) |
| `AC-AUTH-028` | `API-AUTH-001` | `T-006` | #7 | `TestAuthIntegration_RegisterVerifyLoginMe` (`E-01`) (dev OTP path), `TestRegister_CreatesPendingAccountAndSendsCode` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-029` | `API-AUTH-001` | `T-003` | #4 | `TestRegister_ProviderFailureIsReported` (`E-01`), `TestRegister_ProviderFailureKeepsPendingAccount` (`E-01`), `TestRegister_ProviderFailureKeepsPendingAccountAndChallenge` (`E-01`) | [E-01](#evidence-log), [E-07](#evidence-log) |
| `AC-AUTH-030` | `API-AUTH-001` | `T-003` | #4 | `TestRegister_HidesDevOTPInProduction` | [E-01](#evidence-log) |
| `AC-AUTH-031` | `API-AUTH-001` | `T-012` | #13 | `TestAuthIntegration_FailureCodesAreDisambiguated` (`E-12`), `TestRegister_RejectsEmailOwnedByAnotherAccount` (`E-01`), `TestRegister_DuplicateEmailKeyIsEmailConflict` (`E-13`), `TestUserRepository_SoftDeleteFreesPhoneButKeepsEmail` (`E-13`), `TestAuthIntegration_DeletedAccountFreesPhoneButKeepsEmail` (`E-13`) | [E-01](#evidence-log), [E-07](#evidence-log), [E-12](#evidence-log), [E-13](#evidence-log) |

## Evidence Log

Each record is a command that was actually run, the commit it was run against, and the observed
result. `Evidence record` cells above point here instead of asserting a verdict.

| ID | Command | Commit | Observed result |
|---|---|---|---|
| `E-01` | `go test -count=1 -race ./internal/application/auth/...` | `86e2904` | `ok` — handler 1.03s, repository 1.09s, service 6.18s |
| `E-02` | `go test -count=1 -race ./internal/application/user/...` | `86e2904` | `ok` — handler 1.04s, repository 1.07s, service 1.61s |
| `E-03` | `go test -count=1 -race ./internal/pkg/helper/phone/...` | `86e2904` | `ok` — 1.02s |
| `E-04` | `go test -count=1 -race ./internal/pkg/middleware/...` | `86e2904` | `ok` — 1.03s |
| `E-05` | `go test -count=1 -race ./internal/pkg/jwt/...` | `86e2904` | `ok` — 1.02s |
| `E-06` | `go test -count=1 -race ./internal/pkg/db/...` | `86e2904` | `ok` — 1.06s |
| `E-07` | `go test -count=1 -race ./test/integration/...` | `86e2904` | `ok` — 14.52s |
| `E-08` | `TEST_POSTGRES_DSN=… go test -count=1 ./test/integration/ -run TestResend_ConcurrentCallsMintOneCodePostgres -v` | `86e2904` | `PASS` (0.21s) with the DSN; `SKIP` (0.00s) without it, which is what CI does |
| `E-09` | booted API against Postgres with `database.sync: false`, then the HTTP flow | `86e2904` | anonym `/users` `401`; register `202`; verify `201`; `/auth/me` `200`; login `200`; refresh `200`; replay `401`; logout `200`; refresh after logout `401`; active phone `409`; in-cooldown `429` with `retry_after_seconds: 60` |
| `E-10` | `make build`, `go vet ./...`, `make lint`, `make swagger-gen` | `86e2904` | build ok; vet silent; `0 issues`; swagger regenerated with no diff |
| `E-11` | `make migrate-diff NAME=init_schema`, `make migrate-apply`, `make migrate-status` | `86e2904` | 11 up / 4 down statements; applied; `Total: 1 \| Applied: 1 \| Pending: 0` |
| `E-12` | `go test -count=1 -race ./internal/application/auth/... ./internal/application/user/...` and `... ./test/integration/...` | `eec2d4a` | `ok` — auth service 8.87s, user service 1.97s, integration 15.76s; `TestAuthIntegration_FailureCodesAreDisambiguated` green |
| `E-13` | `go test -count=1 -race ./internal/application/user/... ./internal/application/auth/... ./test/integration/...`, `go vet ./...`, `make build`, `make lint` | `4c256b8` | `ok` — user repo 1.10s, user service 1.66s, auth repo 1.10s, auth service 6.84s, integration 18.25s; `TestRegister_DuplicateEmailKeyIsEmailConflict`, `TestUserRepository_SoftDeleteFreesPhoneButKeepsEmail`, and `TestAuthIntegration_DeletedAccountFreesPhoneButKeepsEmail` green; vet silent, build ok, `0 issues` |
| `E-14` | CI `migrate` job: `make migrate-apply`, `make migrate-status`, `go run ./cmd/migration -diff -name=drift_check`, `go test -count=1 -race ./test/integration/ -run Postgres` with `TEST_POSTGRES_DSN` | `1a7d4aa` | `pass` (4m30s / 4m56s) — migrations applied to an empty PostgreSQL, `Pending: 0`; regenerated Atlas diff `No changes detected`; `TestResend_ConcurrentCallsMintOneCodePostgres` ran against the migrated schema |
| `E-15` | `go test -count=1 ./...`, `go vet ./...`, `make build`, `make lint` | `7959b39` | `ok` — `TestNewDatabases_RejectsMySQL` green; MySQL config parsing tests unchanged; vet silent, build ok, `0 issues` |
| `E-16` | CI `migrate` job (rollback step): `make migrate-rollback`, `make migrate-status`, `make migrate-apply` | `2b968f4` | `pass` (3m33s / 4m12s) — the down migration executed; `Pending: 1` after rollback, `Pending: 0` after re-apply |
| `E-17` | `TEST_POSTGRES_DSN=… go test -count=1 -race ./...` and `go test -count=1 -race ./...` (no DSN), plus `go test ./test/integration/ -run Postgres -v` both ways and `make lint` | `f9d270b` | PostgreSQL 15 (migrations applied with `make migrate-apply`, `Pending: 0`): every package `ok`, including `test/integration` 20.2s, `auth/repository` 1.1s, `payment/repository` 2.0s — the last two had failed with cross-package `TRUNCATE` races before the advisory lock. Without the DSN the same `./...` run stays on SQLite and is `ok` (`test/integration` 18.5s), and `TestResend_ConcurrentCallsMintOneCodePostgres` reports `SKIP`; with the DSN it reports `PASS` (0.03s). A DSN pointing at an unmigrated database fails in 0.02s with `missing table "refresh_tokens": run make migrate-apply against it first`. `make lint` → `0 issues` |
| `E-18` | PR #17 CI run: `test`, `lint`, `drift`, `smoke`, and the `migrate` job's `Postgres-only row lock test` (`TEST_POSTGRES_DSN` against `postgres:16`) | `f517739` | all five jobs `pass` (test 6m27s, lint 3m41s, migrate 5m9s, smoke 1m53s, drift 51s) — so CI's PostgreSQL 16 accepted the harness (migrated schema found, advisory lock taken, row-lock test `PASS` instead of `SKIP`) and the SQLite `test` job stayed green on the same commit |
| `E-19` | `go test -count=1 -race ./...` with and without `TEST_POSTGRES_DSN`, `make test-integration-pg`, `make lint`; plus the mutation experiment on `RotateRefreshToken` | `6f701c2` | PostgreSQL 15: `internal/pkg/db` 1.05s, `auth/repository` 1.10s, `test/integration` 19.0s, all `ok`; SQLite: `internal/pkg/db` 1.05s, `auth/repository` 1.08s, `test/integration` 18.7s, all `ok`; `make test-integration-pg` `ok`; `make lint` `0 issues`. Mutation experiment: read-then-write `RotateRefreshToken` **passed** `TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor` on PostgreSQL without a widened window (`ok` 0.03s) and on SQLite (`ok` 0.008s); the same mutant with a 30 ms sleep between read and write **failed** on PostgreSQL with `expected: 1, actual: 8` live successors (0.07s). Source restored afterwards (`git diff` clean) |

## Task Graph

```mermaid
flowchart LR
  T1["T-001 Foundation: config, entities, jwt/sms/phone, auth middleware"] --> T2["T-002 Auth persistence"]
  T2 --> T3["T-003 Auth service + handler + module"]
  T1 --> T4["T-004 User domain: phone identity, remove public account routes"]
  T3 --> T5["T-005 Composition, migration registry, config, Swagger"]
  T4 --> T5
  T5 --> T6["T-006 Unit + integration evidence"]
  T6 --> T7["T-007 ADR, glossary, spec package"]
  T7 --> T8["T-008 Final verification"]
```

## Tasks

- [x] `T-001` Build the authentication foundation
  - Jira: [#2](https://github.com/novriyantoAli/wifi-store/issues/2)
  - Depends on: `None`
  - Requirements: `REQ-AUTH-002`, `REQ-AUTH-005`, `REQ-AUTH-007`
  - Acceptance criteria: `AC-AUTH-005`, `AC-AUTH-026`
  - Contract operations: `API-AUTH-008`
  - Scope:
    - `config.AuthConfig` with Viper defaults and production JWT-secret guard.
    - `user.entity.User` gains `Phone`, `Role`, `Status`, lockout fields; `Email` becomes optional.
    - `internal/pkg/helper/phone` normalizer, `internal/pkg/jwt` manager, `internal/pkg/sms` port + log sender.
    - `reqctx.Principal` and `middleware.Auth`.
  - Verification:
    - `go test ./internal/pkg/helper/phone/... ./internal/pkg/jwt/... ./internal/pkg/middleware/... ./internal/config/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/pkg/helper/phone/... ./internal/pkg/jwt/... ./internal/pkg/middleware/... ./internal/config/...`
    - Result: `ok` (phone 100% statement coverage, jwt 78.3%, middleware 69.1%, config 86.7%)
    - PR/commit: `2d10149`
    - Deviations: None

- [x] `T-002` Implement auth persistence
  - Jira: [#3](https://github.com/novriyantoAli/wifi-store/issues/3)
  - Depends on: `T-001`
  - Requirements: `REQ-AUTH-003`, `REQ-AUTH-005`, `REQ-AUTH-006`
  - Acceptance criteria: `AC-AUTH-011`
  - Contract operations: `API-AUTH-005`, `API-AUTH-006`
  - Scope:
    - `auth.entity.OTPChallenge` and `auth.entity.RefreshToken` (hash-only columns).
    - `auth.repository.AuthRepository`: challenge lifecycle, rotation transaction, per-token and per-user revocation.
    - `user.repository.UserRepository`: `GetByPhone`, `PhoneExists`, phone/status filters.
  - Verification:
    - `go test ./internal/application/auth/repository/... ./internal/application/user/repository/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/auth/repository/... ./internal/application/user/repository/...`
    - Result: `ok` (auth repository 92.3% statement coverage, user repository 84.4%)
    - PR/commit: `2d10149`
    - Deviations: None

- [x] `T-003` Implement the auth domain use cases and endpoints
  - Jira: [#4](https://github.com/novriyantoAli/wifi-store/issues/4)
  - Depends on: `T-002`
  - Requirements: `REQ-AUTH-001`, `REQ-AUTH-003`, `REQ-AUTH-004`, `REQ-AUTH-005`, `REQ-AUTH-006`, `REQ-AUTH-007`, `REQ-AUTH-008`
  - Acceptance criteria: `AC-AUTH-003`, `AC-AUTH-004`, `AC-AUTH-006`–`AC-AUTH-010`, `AC-AUTH-012`–`AC-AUTH-018`, `AC-AUTH-021`–`AC-AUTH-025`, `AC-AUTH-027`, `AC-AUTH-029`, `AC-AUTH-030`
  - Contract operations: `API-AUTH-001`–`API-AUTH-007`
  - Scope:
    - `auth.service` registration, verification, resend, login with lockout, refresh rotation, logout, `me`.
    - `auth.handler` with Swagger godoc, public/protected route registration.
    - `auth.module` fx providers.
  - Verification:
    - `go test ./internal/application/auth/service/... ./internal/application/auth/handler/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/auth/service/... ./internal/application/auth/handler/...`
    - Result: `ok` (service 67.3% statement coverage, handler 59.3%)
    - PR/commit: `2d10149`
    - Deviations: gRPC auth transport intentionally not implemented (design scope).

- [x] `T-004` Move the user domain to phone identity and remove public account routes
  - Jira: [#5](https://github.com/novriyantoAli/wifi-store/issues/5)
  - Depends on: `T-001`
  - Requirements: `REQ-AUTH-001`, `REQ-AUTH-002`, `REQ-AUTH-007`
  - Acceptance criteria: `AC-AUTH-003`, `AC-AUTH-026`
  - Contract operations: `API-AUTH-008`
  - Scope:
    - Remove `POST /users` and `PUT /users/{id}/password` from HTTP; keep the service method for internal use.
    - `UpdateUserRequest.Email` becomes nullable; responses expose `phone`, `role`, `status`.
    - `/users` routes mounted on the protected group; list filters gain `phone` and `status`.
    - gRPC `CreateUser` implementation removed (falls through to `Unimplemented`).
  - Verification:
    - `go test ./internal/application/user/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/user/...`
    - Result: `ok` (user handler 63.2%, user service 54.3%, user repository 84.4%)
    - PR/commit: `2d10149`
    - Deviations: `protoc` is unavailable, so `user.proto` was not regenerated; removing the handler method leaves the embedded `UnimplementedUserServiceServer` returning `Unimplemented`. Recorded in ADR 0001.

- [x] `T-005` Wire composition, migration registry, config, and Swagger
  - Jira: [#6](https://github.com/novriyantoAli/wifi-store/issues/6)
  - Depends on: `T-003`, `T-004`
  - Requirements: all
  - Acceptance criteria: all
  - Contract operations: all
  - Scope:
    - `auth.Module` in `providers.go`; `Server` mounts public auth routes and a protected group for auth/user/payment.
    - `infrastructure.NewJWTManager` / `NewSMSSender` registered in `cmd/api/main.go`.
    - Auth entities registered in `internal/server/migration`; `auth.*` documented in `config.sample.yaml`.
    - Swagger `BearerAuth` security definition and regenerated docs.
  - Verification:
    - `make build && make swagger-gen`
  - Completion evidence:
    - Status: Complete
    - Command/test: `make build`, `make swagger-gen`
    - Result: build succeeded; Swagger generated with paths `/auth/register`, `/auth/register/verify`, `/auth/register/resend-otp`, `/auth/login`, `/auth/refresh`, `/auth/logout`, `/auth/me` and `securityDefinitions.BearerAuth`
    - PR/commit: `2d10149`
    - Deviations: Atlas migration not generated — `migrations/` has no baseline and no PostgreSQL server is reachable in this environment; dev boots use `database.sync`.

- [x] `T-006` Prove acceptance with unit and integration tests
  - Jira: [#7](https://github.com/novriyantoAli/wifi-store/issues/7)
  - Depends on: `T-003`, `T-005`
  - Requirements: all
  - Acceptance criteria: `AC-AUTH-001`, `AC-AUTH-002`, `AC-AUTH-015`, `AC-AUTH-019`, `AC-AUTH-020`, `AC-AUTH-025`, `AC-AUTH-028`
  - Contract operations: `API-AUTH-001`, `API-AUTH-002`, `API-AUTH-004`, `API-AUTH-005`, `API-AUTH-007`
  - Scope:
    - `test/integration/auth_test.go` covers register → verify → me → login, duplicate registration, wrong code, resend cooldown, rotation/replay, logout, lockout.
    - `test/integration/user_test.go` reworked around seeded accounts and protected routes.
  - Verification:
    - `go test ./test/integration/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./test/integration/...`
    - Result: `ok vibe-ddd-golang/test/integration`
    - PR/commit: `2d10149`
    - Deviations: none

- [x] `T-007` Document the decision and the contract
  - Jira: [#8](https://github.com/novriyantoAli/wifi-store/issues/8)
  - Depends on: `T-006`
  - Requirements: all
  - Acceptance criteria: all (documentation evidence)
  - Contract operations: all
  - Scope:
    - `GLOSSARY.md` at repository root.
    - ADR 0001 accepted and indexed.
    - This spec package (requirements, contract, design, tasks) and `docs/specs/README.md` index row.
    - `CLAUDE.md` repo map and authentication section updated.
  - Verification:
    - `bash scripts/repo-map-check.sh`
  - Completion evidence:
    - Status: Complete
    - Command/test: `bash scripts/repo-map-check.sh`
    - Result: `REPO-MAP up to date.`
    - PR/commit: `2d10149`
    - Deviations: `scripts/agentic-docs-check.sh` resolves the git root as the parent directory (`wifi-store/`) where `.claude/` and `docs/` do not exist, so it fails for repository-layout reasons unrelated to this feature.

- [x] `T-009` Close the two-axis code-review findings
  - Jira: [#10](https://github.com/novriyantoAli/wifi-store/issues/10)
  - Depends on: `T-008`
  - Requirements: `REQ-AUTH-001`–`REQ-AUTH-008`
  - Acceptance criteria: `AC-AUTH-004`, `AC-AUTH-010`, `AC-AUTH-012`–`AC-AUTH-014`, `AC-AUTH-019`, `AC-AUTH-020`, `AC-AUTH-026`, `AC-AUTH-029`
  - Contract operations: `API-AUTH-001`, `API-AUTH-002`, `API-AUTH-005`, `API-AUTH-008`
  - Scope:
    - Register evaluates phone status → cooldown → email (with the pending account excluded) before
      any write, so a `pending` re-register no longer self-conflicts and a `429` no longer mutates.
    - Refresh rotation checks `RowsAffected == 1`; the losing concurrent request receives `401`.
    - Verification records the OTP attempt before comparing, matching `API-AUTH-002`.
    - gRPC `UpdateUserPassword` removed so credentials have one transport owner (ADR 0001).
    - Payment routes carry `@Security BearerAuth` + `401` documentation; health/readiness use typed
      DTOs instead of `gin.H`; middleware test uses `enum.CodeOK`.
    - New regression tests for every behaviour above, plus protected-route coverage through the
      `middleware.Auth` group.
  - Verification:
    - `go test ./internal/application/auth/... ./internal/application/user/... ./internal/pkg/middleware/... ./test/integration/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/application/auth/... ./internal/application/user/... ./internal/pkg/middleware/... ./test/integration/...`
    - Result: all packages `ok` — 19 new regression tests across service, repository, and integration
    - Mutation check (these two landed in `2ea521b`, after `E-19`): with the `RowsAffected` guard
      removed, `TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor`
      fails with 8 winners and 8 successors instead of 1; `TestRefresh_ConcurrentRotationYieldsOneSession`
      alone cannot detect it (the serialized read already sees the revoked row), which is why the
      repository-level concurrency test owns this evidence.
    - PR/commit: `0e4b2ae`
    - Deviations: the two findings that need infrastructure were deferred here. The Atlas
      migration was closed by `T-011`; the soft-delete/unique-phone conflict was closed by `T-013`
      (product decision: deleting an account releases its number).
    - Residual, recorded in `design.md` risks: two *simultaneous* registers can both pass the
      cooldown gate before any challenge exists, so the loser may mutate the pending profile before
      its `429`. The sequential case is fixed and proven; closing the concurrent case needs a
      conditional write (`updated_at` optimistic check) or a repository transaction seam, which is a
      separate, explicit change.

- [x] `T-010` Make multi-repository writes atomic with a transaction seam
  - Jira: [#11](https://github.com/novriyantoAli/wifi-store/issues/11)
  - Depends on: `T-009`
  - Requirements: `REQ-AUTH-001`, `REQ-AUTH-003`, `REQ-AUTH-008`
  - Acceptance criteria: `AC-AUTH-001`, `AC-AUTH-004`, `AC-AUTH-010`, `AC-AUTH-029`
  - Contract operations: `API-AUTH-001`, `API-AUTH-003`
  - Scope:
    - `database.Transactor` + `Database.Transaction`; `Database.WithContext` joins the transaction
      carried by the context so repository signatures stay unchanged (ADR 0002).
    - Registration and resend commit the account write and the challenge insert together, with the
      cooldown re-checked inside the transaction; SMS delivery moves after the commit so a provider
      failure still leaves the pending account (AC-AUTH-029).
    - `DatabaseResult.Transactor` exposes the seam through fx; the auth service takes it as a
      dependency.
    - Resend locks the account row (`UserRepository.LockByPhone`, `SELECT … FOR UPDATE`) inside the
      transaction before the cooldown re-check, so concurrent resends cannot leave two live codes.
  - Verification:
    - `go test ./internal/pkg/db/... ./internal/application/auth/... ./test/integration/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test ./internal/pkg/db/... ./internal/application/auth/... ./test/integration/...`
    - Result: all packages `ok`; 5 seam tests plus 3 integration tests
    - Resend evidence: `TestResend_SecondCallWithinCooldownKeepsOneLiveChallenge`,
      `TestResend_ConcurrentCallsMintOneCode`, `TestUserRepository_LockByPhone`. Removing the
      in-transaction cooldown re-check makes the concurrent test mint 6 codes instead of 1.
    - Mutation check: replacing `s.tx.Transaction` with a direct call makes
      `TestRegister_ConcurrentWinnerRollsBackAccountCreation` fail (`expected record not found`) and
      `TestRegister_ConcurrentWinnerRollsBackProfileUpdate` fail (`expected "Siti"`), proving the
      seam — not ordering — is what closes the race.
    - PR/commit: `f6c461e` (resend lock in `6fc3b6a`)
    - Deviations: none.

- [x] `T-011` Ship the first Atlas migration and verify the runtime on Postgres
  - Jira: [#12](https://github.com/novriyantoAli/wifi-store/issues/12)
  - Depends on: `T-010`
  - Requirements: all (deployment path)
  - Acceptance criteria: all (environment evidence)
  - Contract operations: all
  - Scope:
    - Generate `migrations/20261223004546_init_schema.{up,down}.sql` from the registered
      entity set with `make migrate-diff` (the connected database was empty; `migrate-init`
      only baselines an existing database and produced a schema-comment stub).
    - Apply to the development database named in `config.yaml`, confirm status, and boot the API
      with `database.sync: false` to prove the migration — not auto-migrate — defines the schema.
    - Add a Postgres-gated integration test for the row lock (`TEST_POSTGRES_DSN`).
  - Verification:
    - `make migrate-diff NAME=init_schema`, `make migrate-apply`, `make migrate-status`
    - boot + `/healthz`, `/readyz`, full auth flow over HTTP, `go test ./test/integration/ -run Postgres`
  - Completion evidence:
    - Status: Complete
    - Command/test: `make migrate-diff NAME=init_schema` → 11 up statements / 4 down; `make migrate-apply`
      → applied, `make migrate-status` → `Total: 1 | Applied: 1 | Pending: 0`
    - Schema: `otp_challenges`, `payments`, `refresh_tokens`, `users` (+ unique indexes on
      `users.phone`, `users.email`, `refresh_tokens.token_hash`)
    - Runtime on Postgres with `sync: false`: `healthz=200 readyz=200`, no auto-migration in the
      boot log, and a login for an account created earlier returns `OK` with `status: active`
    - HTTP flow: anonymous `/users` → `401 UNAUTHORIZED`; register → `202` with `dev_otp`;
      verify → `201` with `status: active`; `/auth/me` → `200`; login with `0812-0000-0001` → `200`;
      refresh rotation → `200` with a new token, replay of the old token → `401`; logout → `200`,
      refresh after logout → `401`; register on an active phone → `409`; re-register inside the
      cooldown → `429` with `retry_after_seconds: 60`
    - Row lock on Postgres: `TestResend_ConcurrentCallsMintOneCodePostgres` passes 3/3 runs (one
      success, five throttled, one live challenge). Removing `LockByPhone` makes it fail with
      **6 successes and 6 live challenges**, proving the lock — not the re-check alone — is what
      serializes on Postgres.
    - PR/commit: `86e2904`
    - Deviations: the row-lock test skips when `TEST_POSTGRES_DSN` is unset; the CI `migrate` job
      now provides it and runs the test against the migrated schema (`E-14`).

- [x] `T-012` Disambiguate the auth failure result codes
  - Jira: [#13](https://github.com/novriyantoAli/wifi-store/issues/13)
  - Depends on: `T-009`
  - Requirements: `REQ-AUTH-001`, `REQ-AUTH-002`
  - Acceptance criteria: `AC-AUTH-003`, `AC-AUTH-006`, `AC-AUTH-007`, `AC-AUTH-031`
  - Contract operations: `API-AUTH-001`, `API-AUTH-002`, `API-AUTH-003`, `API-AUTH-008`
  - Scope:
    - Add `PHONE_ALREADY_REGISTERED`, `EMAIL_ALREADY_REGISTERED`, `INVALID_PHONE_NUMBER` to
      `enum.ResultCode` with dedicated `response.New*Exception` constructors, gRPC mappings, and
      default messages.
    - Emit them from register, verify, resend, the duplicate-key paths, and `PUT /users/{id}`;
      login keeps `401 UNAUTHORIZED` for an unparseable phone to avoid an enumeration oracle.
    - Bump requirements to revision 2 (adds `AC-AUTH-031`) and the contract to revision 2 with a
      compatibility note; name the codes in the Swagger responses.
  - Verification:
    - `go test ./internal/application/auth/... ./internal/application/user/... ./test/integration/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -count=1 -race ./internal/application/auth/... ./internal/application/user/... ./test/integration/...`
    - Result: all packages `ok`; `TestAuthIntegration_FailureCodesAreDisambiguated` asserts the four
      causes produce four distinct codes at HTTP level
    - PR/commit: `eec2d4a`
    - Deviations: none. Login is deliberately excluded (see scope).

- [x] `T-014` Run the whole test harness on PostgreSQL
  - Jira: [#16](https://github.com/novriyantoAli/wifi-store/issues/16) — a follow-up to `T-013`,
    recorded after the fact like #2–#14.
  - Depends on: `T-013`
  - Requirements: none (test harness; no requirement changes behaviour)
  - Acceptance criteria: strengthens the evidence for `AC-AUTH-019`, `AC-AUTH-031`, and the
    `T-013` partial-index rule without changing their expected behaviour
  - Contract operations: none (no transport change)
  - Scope:
    - `TEST_POSTGRES_DSN` switches the whole harness (`testutil.SetupTestDB`) onto PostgreSQL instead
      of enabling one test; unset keeps in-memory SQLite, so `make test` still runs without a server.
    - The PostgreSQL path takes its schema from the committed migrations and never from
      `AutoMigrate`, so the suite checks the migrations; `SetupTestDatabase` truncates the owned
      tables so every test still starts empty.
    - Serialise test **packages** with a session advisory lock on a dedicated single-connection pool:
      `go test ./...` runs packages as parallel processes, and one package's `TRUNCATE` would
      otherwise delete rows another is asserting on.
    - Fail fast with `run make migrate-apply against it first` when the DSN points at an unmigrated
      database, instead of an unrelated repository error in whichever test runs first.
    - Fold `TestResend_ConcurrentCallsMintOneCodePostgres` onto the harness instead of its own
      `gorm.Open`, and add `make test-integration-pg`.
  - Verification:
    - `go test ./...` with and without `TEST_POSTGRES_DSN`; `make lint`.
  - Completion evidence:
    - Status: Complete
    - Command/test: `TEST_POSTGRES_DSN=… go test -count=1 -race ./...`; `go test -count=1 -race ./...`;
      `go test ./test/integration/ -run Postgres -v` with and without the DSN; `make lint` (`E-17`);
      PR #17 CI on `postgres:16` (`E-18`).
    - Result: both modes `ok`; the row-lock test reports `PASS` with the DSN and `SKIP` without it,
      which is the behaviour the spec described before the change.
    - Deviations: at the time of `T-014` CI was untouched — the `test` job kept the SQLite suite and
      the `migrate` job kept the only PostgreSQL run. `T-015` closed that gap, so the `migrate` job
      now runs the whole suite against its migrated database.

- [x] `T-015` Pin the test pool only on SQLite, and run the suite against PostgreSQL in CI
  - Jira: [#18](https://github.com/novriyantoAli/wifi-store/issues/18) — the retro follow-up to
    `T-014`, discovered by re-reading the session that merged it.
  - Depends on: `T-014`
  - Requirements: none (test harness)
  - Acceptance criteria: strengthens the evidence for `AC-AUTH-019` and `AC-AUTH-021` without
    changing their expected behaviour
  - Contract operations: none
  - Scope:
    - Move the "pin the pool to one connection" rule behind `testutil.PinSQLitePool`: it pins on
      SQLite (whose in-memory database lives per connection) and is a no-op on PostgreSQL, where a
      pin serialises the goroutines a concurrency test wants to race.
    - Replace the six hand-rolled pins with the helper, and drop `pendingAccount`'s `maxOpenConns`
      parameter, whose only two call sites both passed `1`.
    - Run the whole integration suite in the CI `migrate` job, which already has a migrated
      PostgreSQL and a `TEST_POSTGRES_DSN`, instead of `-run Postgres` (one test).
  - Verification:
    - `go test -race ./...` with and without `TEST_POSTGRES_DSN`; `make test-integration-pg`; CI.
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -count=1 -race ./...` both modes; `make test-integration-pg`;
      `make lint` (`E-19`).
    - Result: both modes `ok`. The mutation experiment in the deviations is the evidence that the
      pin change is necessary, not that it is sufficient.
    - Deviations: **unpinning is necessary but not sufficient.** A deliberately non-atomic
      `RotateRefreshToken` (read-then-write without the `revoked_at IS NULL` predicate) still
      passes `TestRotateRefreshToken_ConcurrentCallsStoreOneSuccessor` in a single run on
      PostgreSQL: the read-to-write window is sub-millisecond, so scheduling usually serialises the
      eight contenders and the test falls back to checking the row-count guard. Widening the same
      window with a 30 ms sleep makes that mutant fail on PostgreSQL with eight successors, which
      proves the connection-level race is real and that the test does not force the interleaving. A
      deterministic interleaving test — two explicit transactions, one held open across a barrier —
      is the remaining follow-up, deliberately left out of this task.

- [x] `T-013` Release a deleted account's phone
  - Jira: [#14](https://github.com/novriyantoAli/wifi-store/issues/14) — the deferred half of
    `T-009`, recorded after the fact like #2–#13.
  - Depends on: `T-012`
  - Requirements: `REQ-AUTH-002` ("at most one **non-deleted** account per number")
  - Acceptance criteria: `AC-AUTH-007`, `AC-AUTH-031`
  - Contract operations: `API-AUTH-001`
  - Scope:
    - Make `users.phone` unique only among live rows: partial unique index
      `WHERE deleted_at IS NULL`, declared on the entity so `migrate-diff` stays clean.
    - Keep `users.email` unconditionally unique so a soft-deleted account still reserves its
      address (`AC-AUTH-031` unchanged); free the address only with a hard delete.
    - When a create collides, name the field after the transaction rolls back: a live phone owner
      means `PHONE_ALREADY_REGISTERED`, otherwise `EMAIL_ALREADY_REGISTERED`. A failed `INSERT`
      aborts the Postgres transaction, so the disambiguating lookup cannot run inside it.
    - Ship the Atlas migration `20261223090000_reusable_phone_after_delete` (up + down, phone only).
    - Refuse `database.driver: mysql` at service boot (`NewDatabases`), since MySQL cannot express
      the partial index; the migration CLI stays driver-agnostic for generic boilerplate use.
    - Prove that live duplicates still conflict, a deleted row frees only the phone, and the HTTP
      flow reports the reserved email with the email code.
  - Verification:
    - `go test ./internal/application/user/... ./internal/application/auth/... ./test/integration/...`
  - Completion evidence:
    - Status: Complete
    - Command/test: `go test -count=1 -race ./internal/application/user/... ./internal/application/auth/... ./test/integration/...`
    - Result: all packages `ok`; `TestUserRepository_SoftDeleteFreesPhoneButKeepsEmail` proves live
      conflicts still raise `gorm.ErrDuplicatedKey`, the deleted row releases the phone, and the
      same email is still rejected; `TestAuthIntegration_DeletedAccountFreesPhoneButKeepsEmail`
      drives register → verify → delete → `EMAIL_ALREADY_REGISTERED` → register with a fresh email
      → verify over HTTP and shows the old password and token stop working;
      `TestRegister_DuplicateEmailKeyIsEmailConflict` pins the code mapping for a create collision;
      `TestNewDatabases_RejectsMySQL` proves the service fails fast instead of silently keeping the
      number reserved on a driver without partial indexes (`E-15`).
    - Migration: authored with the DDL GORM derives from the new tag and the existing index name,
      because no PostgreSQL/Atlas was reachable in the authoring environment. The CI `migrate` job
      then applied it to an empty PostgreSQL, confirmed `Pending: 0`, and regenerated an Atlas diff
      that reported no changes — so the committed DDL matches the registered entities (`E-14`).
    - PR/commit: `4c256b8`, `7959b39`
    - Deviations: none functionally. `db.Setup`/`AutoMigrate` based test databases get the partial
      index from the tag, which is what the SQLite tests assert; the CI `migrate` job applies the
      real migration to PostgreSQL. Partial indexes are Postgres/SQLite only: GORM's MySQL driver
      silently drops `index.Where`, so `NewDatabases` refuses `database.driver: mysql` at boot
      instead of restoring the squatted-number bug.

- [x] `T-008` Final verification
  - Jira: [#9](https://github.com/novriyantoAli/wifi-store/issues/9)
  - Depends on: `T-007`
  - Scope: whole-feature gates.
  - Verification and evidence:
    - `make build` — passed.
    - `go vet ./...` — no findings.
    - `make test` — all packages `ok`; no failures.
    - `make lint` — `0 issues.`
    - `make swagger-gen` — regenerated successfully, no failures.
    - `bash scripts/repo-map-check.sh` — up to date.

## Final Verification

- [x] Every acceptance criterion has passing evidence.
- [x] No externally observable behavior lacks a requirement ID.
- [x] No out-of-scope behavior was implemented (password reset, admin roles, real SMS provider, gRPC auth excluded).
- [x] Required ADRs (0001) match the implementation.
- [x] Generated Swagger matches the approved contract for the seven auth paths and security definition.
- [x] Applicable tests, build, lint, and generated-file checks pass.
- [x] Migration and booted-API runtime probe — first migration generated, applied, and verified on
  Postgres; the API booted with `database.sync: false` and the full auth flow was exercised over HTTP
  (see `T-011`). CI applies the committed migrations to an empty PostgreSQL, round-trips the down
  migration, and fails on any entity/migration drift, so a schema change without a migration is
  caught automatically (`E-14`, `E-16`).
- [x] Deviations are recorded in the design and in ADR 0001 rather than only here.

## Approval

- [x] Requirements and design are Approved and revision-pinned above.
- [x] Applicable API contract is Approved and revision-pinned above.
- [x] Every acceptance criterion has exactly one evidence owner.
- [x] Every task has bounded scope, dependencies, Jira mapping, and verification.
- [x] Task graph includes all required work and ends at Final Verification.
- [x] No task introduces behavior or architectural rationale absent from predecessor artifacts.
- **Approved by**: Product owner (feature design interview)
- **Approved at**: 2026-12-23
