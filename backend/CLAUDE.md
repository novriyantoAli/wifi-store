# CLAUDE.md

Guidance for Claude Code (claude.ai/code) working in this repository.

## What this is

A general-purpose Go DDD boilerplate for service APIs: an fx composition root, a
standardized response envelope, a reusable `internal/pkg` library layer, and Atlas migrations.
Phone-number authentication (OTP-verified registration, password login, JWT access tokens with
rotating refresh tokens) lives in `internal/application/auth/` and is described in
[ADR 0001](docs/adr/0001-phone-otp-auth-and-jwt-tokens.md). Field-level encryption exists only for
reversible provisioning credentials (`internal/pkg/secretbox`, AES-256-GCM); it is not a general
layer. Two example domains (`user`, `payment`) demonstrate the domain pattern; `auth` is the
reference for authenticated flows.

## Common commands

Run inside `backend/`; `make help` lists the targets. Three carry a precondition it cannot state:

- `make verify` is the gate a change must pass — formatting, vet, lint at CI's scope, the race suite,
  and every drift check. It is the gate, not the inner loop: while iterating, `make check` plus the
  touched package's `go test` is enough, and `make verify` runs once, after the last code change. A
  docs-only edit needs only `make check`.
- `make test-integration-pg` needs `TEST_POSTGRES_DSN` pointing at a disposable, already-migrated
  database; `make test-db NAME=<name>` creates one on the configured server from `database.*` /
  `DATABASE_*`, applies the committed migrations, and prints the `TEST_POSTGRES_DSN` line.
- `make check-migrations` needs a database too (`MIGRATION_DEV_DSN` overrides the configured one).

Run a gate bare, or after `set -o pipefail`: `make check 2>&1 | tail -60` returns `tail`'s
exit status, so a failing gate reads as success and the `&&` after it runs.

Start changes on a ticket branch (`ticket/<id>-<slug>`): the pre-commit `no-commit-to-branch` hook
refuses commits to `main`.

`TEST_POSTGRES_DSN` moves the **whole** harness onto PostgreSQL: `testutil.SetupTestDatabase` opens
that database instead of in-memory SQLite, expects the committed migrations to be applied
(`make migrate-apply`) and truncates the owned tables before each test. Unset — the default, and what
the CI `test` job does — keeps every test on SQLite. Row locks and partial unique indexes are only
observable on PostgreSQL, so that is where `TestResend_ConcurrentCallsMintOneCodePostgres` and any
concurrency proof mean anything; `testutil.PinSQLitePool` pins the pool to one connection only where
SQLite needs it, and the harness serialises test packages behind an advisory lock, so `go test ./...`
needs no `-p` flag. The CI `migrate` job runs the whole suite against its migrated PostgreSQL, so the
PostgreSQL path is exercised on every push and PR.

### Migrations (Atlas, `cmd/migration`)

| Target | Purpose |
|--------|---------|
| `make migrate-status` | show migration state |
| `make migrate-apply` | apply pending migrations |
| `make migrate-rollback` (`VERSION=`) | roll back last (or to a version) |
| `make migrate-init NAME=init_schema` | generate the initial migration |
| `make migrate-diff NAME=add_x` (`DEV_DSN=` optional) | diff entities → new migration |

`migrate-init` baselines the **connected** database (it emits the difference from what is already
there, so an empty database yields a schema-comment stub). Use `migrate-diff` to generate the schema
**from the registered entities**; that is the command for a first migration on an empty database.

`migrate-diff` uses `database.*` / `DATABASE_*` as the existing schema when `DEV_DSN` is
omitted. It builds the registered GORM entities in a temporary PostgreSQL schema or MySQL
database, compares the two schemas, and removes the temporary namespace. Use `DEV_DSN` only
to override the existing database connection; staging/production never use the implicit fallback.

Entities owned by the service are listed in
[`internal/server/migration/migration.server.go`](internal/server/migration/migration.server.go)
(`entities()`), which drives both dev auto-migrate and Atlas diffing.

## Architecture

fx-based layered shape. The repo map below is the lookup index — consult it before
grepping; open source files only for the symbol you actually need.

<!-- REPO-MAP:START — format: path | purpose | key symbols. Regenerate by scanning `find cmd infrastructure internal -type d` after structural changes. -->
```
cmd/api                    | HTTP+gRPC bootstrap: signals + fx graph + shutdown | main.go, server.go
cmd/migration              | Atlas migration CLI                                | config/
infrastructure             | composition root: fx providers                     | database.go (named "main_db"), redis.go, rabbitmq.go, auth.go (JWT + SMS), secretbox.go, lifecycle.go, common.go
internal/config            | Viper config structs — ALL runtime knobs           | Config, AuthConfig, IsProduction()
internal/common/enum       | stable result codes clients branch on              | result_code.enum.go
internal/common/params     | fx DI bundle injected into repositories            | Params{Ctx, MainDB, Redis*, RabbitMQ*, Publisher*} (*nilable)
internal/common/type       | envelope DTOs                                      | Response, ResponseAPI
internal/pkg/response      | envelope render + business errors                  | Send, Render, Validate, New*Exception(msg).WithCause(err)
internal/pkg/reqbind       | body/query binding seam                            | Bind, BindQuery, Query
internal/pkg/idempotency   | the one Idempotency-Key window                     | MinKeyLength, MaxKeyLength, Key
internal/pkg/reqctx        | request-scoped accessors                           | RequestID, StartTime, Requested/SelectedVersion, Principal
internal/pkg/reason        | shared 5–300 character reason window (wifi-2)      | Validate, MinLength, MaxLength, Refusal
internal/pkg/middleware    | global chain, order matters                        | CorsMiddleware → RequestInit → ResponseInit → Recovery; Auth (protected groups); RequireRole (staff groups); ProviderScope (Provider groups)
internal/pkg/jwt           | HS256 access tokens                                | Manager.Issue, Manager.Parse, Claims, ErrInvalidToken
internal/pkg/sms           | transactional SMS delivery port                    | Sender, LogSender
internal/pkg/secretbox     | AES-256-GCM for reversible credentials (ADR 0005) | Box, New, Seal, Open
internal/pkg/db            | gorm wrapper + transactions + pagination/jsonraw/cache | Database (embeds *gorm.DB), WithContext (joins ambient tx), Transaction/Transactor, paginate, RowExists, DeclaredColumns
internal/pkg/redis         | optional Redis client + pagination                 | connect, action, paginate
internal/pkg/rabbitmq      | optional AMQP events pub/sub                       | Publisher, Subscriber, Event, Message
internal/pkg/logger        | zap setup                                          | InitializeLogger
internal/pkg/validation    | validator setup + map validators                   | Setup, Validate
internal/pkg/migration     | Atlas engine driving cmd/migration                 | service.migration.go
internal/pkg/grpcstatus    | AppError → gRPC status mapping                     | grpcstatus.go
internal/pkg/portals       | captive-browser classification (wifi-2)            | Runtime, Classify, HandoffAllowed
internal/pkg/tripay        | Tripay merchant client and callback HMAC (wifi-2)  | Client, NewClient, CreateRequest, Transaction, VerifyCallbackSignature
internal/pkg/helper/*      | small utils                                        | apperror, convert, crypto, env, ginctx, hmac, httpclient, idgen, phone (E.164), pointer, response (BuildResponse), time
internal/testutil          | test harness; outside `internal/pkg` so the library layer imports no domain | router.go, database.go, fixtures.go, logger.go, transactor.go, mocks.go (shared repository and service doubles for user, auth, payment, provider, catalog, store, provisioning), provisioning.go (no-op provisioning gateway and service doubles; `order` and `wallet` own theirs in `<domain>test`)
internal/application/auth  | phone auth — registration/OTP, login, sessions     | entity, dto, repository, service, handler (+tests), module.go
internal/application/user  | REFERENCE domain — mirror this                     | entity, dto, repository, service, handler (+gRPC), module.go, *_test.go
internal/application/payment | 2nd example; cross-domain dep on user            | same shape
internal/application/provider | marketplace Provider aggregate: applications, decisions, switches (wifi-2) | entity, dto, repository, service, handler, scope.go, module.go
internal/application/catalog | marketplace Products, one visible price, public Storefront (wifi-2) | entity, dto, repository, service, handler, module.go
internal/application/wallet | marketplace ledger, derived Wallet, checkout debit, provider earning credit and reversal, Tripay Top-Ups and callbacks, Customer-Service money paths (wifi-2) | entity, repository (Ledger, TopUp, Adjustment), service, handler, wallettest (service double), module.go
internal/application/store | marketplace captive sessions (wifi-2)              | entity, dto, repository, service (RequireLive), handler, module.go
internal/application/order | marketplace checkout, timeline, cancellation, owner/Provider/CS reads, CS search and refund, settlement pending read (wifi-2) | entity, dto, repository, service (account gateway), handler, ordertest (service double), module.go
internal/application/provisioning | marketplace credentials, adapters, retries (wifi-2) | entity, dto, repository, service (adapters, documents, scheduler), handler, module.go
internal/application/settlement | marketplace Provider Balance derivation and withdrawals (wifi-2) | entity, dto, repository, service (balance derivation, withdrawal policy, provider and ledger gateways), handler, module.go
internal/server/api        | route composition, swagger, health                 | providers.go (register domain Modules), module.go (Server, RegisterRoutes)
internal/server/grpc       | in-process gRPC server + stubs                     | proto/{user,payment}
internal/server/migration  | entity registry — single source of truth           | entities(), ListTableEntity()
docs/specs                 | feature requirements, API contracts, design, tasks | README.md, 0000 template, wifi-1-phone-auth, wifi-2-provider-marketplace
docs/adr                   | ADRs (protocol: writing-adr skill)                 | README.md index, 0000 template
docs/diagram               | Mermaid diagrams (protocol: writing-diagram skill) | README.md index, 0000 template
```
<!-- REPO-MAP:END -->

**Composition root.** `cmd/api/main.go` only supplies the signal-aware `app_context`,
provides `config.NewConfig` + the `infrastructure.*` constructors, invokes
`InitializeLogger`/`InitializeValidation`, mounts `serverapi.Module` plus
`grpcserver.Module`, and invokes `Run`. All singleton wiring lives in `infrastructure/`.
The primary DB is a **named** result (`name:"main_db"`).

**Transactions.** `*db.Database` implements `db.Transactor`. `db.Transaction(ctx, fn)` opens a
transaction and passes a context carrying it; `Database.WithContext` — which every repository already
calls — returns that handle, so repository signatures never change and a nested `Transaction` joins
the outer one. A use case that writes across repositories takes `db.Transactor` (fx provides it in
`DatabaseResult`) and wraps the writes. Domain errors returned from `fn` roll everything back, so map
them after the boundary. See [ADR 0002](docs/adr/0002-context-carried-transaction-seam.md).

**Params bundle.** Repositories inject
[`params.Params`](internal/common/params/params.go) (`fx.In`) and read `p.MainDB`
(a `*db.Database` that embeds `*gorm.DB`). Redis/RabbitMQ/Publisher are also on the
bundle and may be **nil** (both are optional — see Config). Repository methods take
`context.Context` and call `r.db.WithContext(ctx)...` so request ids propagate.

**Layering.** Dependencies point one way: `internal/application` may import
`internal/pkg`, never the reverse. When a shared package needs something from a domain, the
package declares a narrow port and the domain adapts it — `middleware.ProviderScopeResolver` is
the worked example. `depguard` enforces this in `make lint`.

**Domain anatomy.** Handlers stay thin: `reqbind.Bind`/`BindQuery` → `response.Validate`
→ service → `response.Send` (success) or `response.Render` (error). Business rules live in
`service`, which returns `*response.AppError` constructors (`NewNotFoundException`,
`NewConflictException`, `NewBadRequestException`, …) — never raw transport errors.

**Response envelope.** Every handler emits one shape:
`{requestId, code, message, debug{version,error,startTime,endTime,runtimeMs}, data}`.
Clients branch on `code` (stable, in
[`internal/common/enum/result_code.enum.go`](internal/common/enum/result_code.enum.go)),
never on `message`. `X-Request-Id` (`req_` + UUIDv7) is echoed on every response.
The envelope is built by the middleware chain: `RequestInit` (stamps id/startTime) →
`ResponseInit` (installs the `send` fn handlers call) → `Recovery` (panic → 500 envelope),
all mounted globally in [`internal/server/api/module.go`](internal/server/api/module.go).

**Config.** Viper + `config.yaml` (see `config.sample.yaml`); every value overridable by
env. `internal/config/config.go` holds the structs; `cfg.IsProduction()` gates gin mode /
zap encoder. Redis (`redis.host`) and RabbitMQ (`rabbitmq.uri`) are optional — leave them
empty to boot on Postgres alone. `database.sync: true` runs GORM auto-migrate on boot (dev).
The marketplace feature adds `config.MarketplaceConfig` (`marketplace.*`): business defaults,
Tripay keys, and `credential_key` (production must override the development default).

**Routing.** Health (`/healthz`, `/readyz`) mounts at the root; domains mount under
`/api/v1`. Auth credential routes, the Storefront, captive sessions, and the Provider
provisioning surface (`/provider-provisioning/{token}/...`, authenticated by its own token) mount on
the public group; every other domain route mounts on the authenticated group. Inside it, the composition
root declares one gated group per role — `/provider` (`middleware.ProviderScope`),
`/admin` (`middleware.RequireRole(admin)`), and `/cs` (`RequireRole(customer_service, admin)`) —
and handlers mount on them; a handler never re-checks a Role its group already enforced.
Swagger UI at `/swagger/index.html`.

**Authentication.** Phone number is the account identity. `POST /auth/register` creates a
`pending` account plus a hashed OTP challenge; `POST /auth/register/verify` activates it and
returns a token pair. Login is phone + password with DB-backed lockout; sessions are opaque
refresh tokens stored hashed and rotated on use; access tokens are HS256 JWTs verified by
`middleware.Auth` and surfaced as `reqctx.Principal`. All credential state lives in PostgreSQL
because Redis is optional here, and the service refuses `database.driver: mysql` at boot: releasing
a deleted account's phone relies on a partial unique index, which MySQL cannot express. Every domain route except the public auth endpoints is mounted on
the authenticated group, so a new domain's `RegisterRoutes` receives the protected group — plus
any gated group it needs (see **Routing**). Auth
knobs live in `config.AuthConfig` (`auth.*`); SMS goes through `sms.Sender` (`log` provider by
default). Accounts are created only through auth — the `user` domain owns profile reads/updates.
See [ADR 0001](docs/adr/0001-phone-otp-auth-and-jwt-tokens.md) and
[docs/specs/wifi-1-phone-auth/](docs/specs/wifi-1-phone-auth/requirements.md).

**gRPC transport.** `internal/server/grpc` owns one in-process `*grpc.Server` served from
`cmd/api` on `api.grpc_port` (default `9090`). Domain gRPC handlers live beside HTTP
handlers and call the same service layer. Reflection, health, and interceptors are
intentionally omitted for the internal-only be-general pattern. Regenerate stubs with
`make proto`.

**Feature and architecture docs.** Feature specs live in [`docs/specs/`](docs/specs/) as one
package per Jira feature: `requirements.md` (behavior), `api-contract.md` when transport behavior
changes (exact wire contract), `design.md` (repository solution), and `tasks.md` (Jira-linked
execution/evidence). ADRs live in [`docs/adr/`](docs/adr/) and diagrams live in
[`docs/diagram/`](docs/diagram/). Feature designs link durable ADRs and diagrams instead of
duplicating them.

## Adding a domain

Follow the [`golang-ddd-domain` skill](.claude/skills/golang-ddd-domain/SKILL.md) — the
authoritative protocol (file anatomy, build order, 4-point registration checklist, hard
rules). Mirror `internal/application/user/`. Or run `/deliver-domain <domain> <behavior>`.

## Conventions

`.claude/skills/golang-ddd-domain/SKILL.md` is the authoritative domain convention set.
Architecture sections above are orientation, not a second implementation rubric.
[`CODING_STANDARDS.md`](CODING_STANDARDS.md) holds the judgement rules code review enforces; the
mechanical ones live in `make verify`.

## Agentic tooling (`.claude/`)

Skills, commands, and agents live in `.claude/`. Skills are the authoritative protocols;
commands and agents point at them — don't duplicate their content elsewhere. Codex discovers
the same skills through the per-file symlinks under `.agents/skills/`, while `AGENTS.md` points
directly to this file.

**Lookup order (token discipline):** repo map above → relevant skill → the one source file
you need. Don't tree-walk or read whole packages; `internal/application/user/` is the only
domain worth reading end-to-end (it's the reference).

**Primary commands** (invoke as `/name <args>`):

| Command | Purpose |
|---|---|
| [`/deliver-domain`](.claude/commands/deliver-domain.md) | Create or extend a domain and run all applicable delivery checks |
| [`/write-spec`](.claude/commands/write-spec.md) | Convert Jira/PRD input into gated requirements, API contract, design, and tasks |
| [`/write-docs`](.claude/commands/write-docs.md) | Route architecture documentation to ADR, diagram, or both |
| [`/review-domain`](.claude/commands/review-domain.md) | Domain and approved-contract review of a domain or current diff (spawns `ddd-reviewer`) |

Quick start:

```text
/write-spec PD-1234 add scorecard template management
/deliver-domain payment add a refund endpoint
/write-docs document the payment retry strategy
/review-domain payment
```

**Utility commands** (standalone safety-sensitive workflows):

| Command | Purpose |
|---|---|
| [`/add-migration`](.claude/commands/add-migration.md) | Atlas migration from entity changes (`migrate-diff` workflow) |
| [`/verify-api`](.claude/commands/verify-api.md) | Boot the API + probe envelope shape (local twin of CI smoke job) |

```text
/add-migration add_payment_status
/verify-api payment
```

Their underlying skills are loaded automatically by `/deliver-domain` when applicable.

CI (`.github/workflows/ci.yml`) enforces on push/PR: vet + race tests + build, REPO-MAP
freshness (`scripts/repo-map-check.sh`), agentic registry integrity
(`scripts/agentic-docs-check.sh`), spec task/evidence consistency
(`scripts/spec-tasks-check.sh`), domain boundary integrity
(`scripts/domain-boundary-check.sh`: a domain's repository imports no other domain),
swagger drift, migration apply + rollback round-trip + entity/
migration drift, the Postgres concurrency tests, and a booted-API smoke probe. The failure modes that
look like code but are not — a job that never reached a runner — are in
[`docs/agents/ci.md`](docs/agents/ci.md), with the pre-flight for changing repository visibility.

**Skills** (auto-trigger by topic):

| Skill | Triggers on |
|---|---|
| [`golang-ddd-domain`](.claude/skills/golang-ddd-domain/SKILL.md) | adding/changing domain code (entity, dto, repo, service, handler) |
| [`agentic-delivery`](.claude/skills/agentic-delivery/SKILL.md) | autonomous implementation, validation, review, and repair loops |
| [`atlas-migration`](.claude/skills/atlas-migration/SKILL.md) | generating, reviewing, and validating Atlas migrations |
| [`api-runtime-verification`](.claude/skills/api-runtime-verification/SKILL.md) | safely booting and probing the local API |
| [`writing-spec`](.claude/skills/writing-spec/SKILL.md) | Jira-driven requirements, API contracts, design, task mapping, and evidence |
| [`writing-adr`](.claude/skills/writing-adr/SKILL.md) | documenting architectural decisions |
| [`writing-diagram`](.claude/skills/writing-diagram/SKILL.md) | Mermaid diagrams, sequences, ERDs |

**Agents** (spawn via the Agent/Task tool):

| Agent | Use for |
|---|---|
| [`ddd-reviewer`](.claude/agents/ddd-reviewer.md) | read-only domain and approved-contract compliance review |
| [`docs-writer`](.claude/agents/docs-writer.md) | drafting ADRs/diagrams as part of a larger change |

## Agent skills

### Issue tracker

Issues live in GitHub Issues of `novriyantoAli/wifi-store` via the `gh` CLI; specs stay versioned
under `docs/specs/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary; `ready-for-agent` gates agent-pickable work. See
`docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` at the repository root, ADRs and diagrams under `backend/docs/`. See
`docs/agents/domain.md`.
