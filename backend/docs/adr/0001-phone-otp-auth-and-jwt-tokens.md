# 0001. Phone-number accounts with OTP-verified registration and JWT access tokens

- **Status**: Accepted
- **Date**: 2026-12-23
- **Deciders**: Product owner (feature interview), engineering
- **Related ADRs**: —

## Context

The service had no authentication at all: the `user` domain exposed unauthenticated CRUD, the
`User` entity had only an email identity, and no token, session, or OTP infrastructure existed.
WiFi Store customers are walk-in buyers who identify themselves by phone number, not email, and
the hotspot flow already treats the phone number as the customer's key.

Three forces constrained the choice:

- Redis and RabbitMQ are optional in this template (`redis.host` / `rabbitmq.uri` empty boots on
  PostgreSQL alone), so session or OTP state cannot depend on Redis being present.
- SMS delivery must be swappable: no provider account exists yet, and the frontend has to be
  buildable and testable before one does.
- The repository convention is that every domain is a self-contained `internal/application/<d>/`
  package with the standard entity/dto/repository/service/handler anatomy.

## Decision

Phone numbers are the account identity. Registration is two-step: `POST /auth/register` creates a
`pending` account and a hashed 6-digit OTP challenge, `POST /auth/register/verify` activates the
account and returns the first token pair. Login is phone + password; the OTP is a one-time proof
of phone ownership, never a login mechanism.

Authentication state lives in PostgreSQL, not Redis: `otp_challenges` stores only SHA-256 hashes of
codes, and `refresh_tokens` stores only SHA-256 hashes of opaque refresh tokens with revocation
and rotation metadata. Access tokens are short-lived HS256 JWTs carrying `sub`, `role`, `iss`,
`iat`, and `exp`, verified by `internal/pkg/middleware.Auth`; the `role` claim is issued now with
the value `customer` although only one role exists. Token lifecycle rules: 15-minute access tokens,
30-day refresh tokens, refresh rotated atomically (old token revoked, successor stored in the same
transaction), logout revokes one token or every token of the caller.

SMS delivery sits behind `sms.Sender`; the shipped implementation is `LogSender`, which writes the
message (including the code) to the application log. The generated code is echoed in API responses
only outside production.

Credentials live in a new `auth` domain; the `user` domain keeps profile reads and updates. Account
creation and password changes are removed from the `user` transport surface so a single code path
owns them.

Deleting an account soft-deletes the row: history stays, while the partial unique index on
`users.phone` (`deleted_at IS NULL`) releases the number for a future registration, whose OTP step
proves ownership again. `users.email` stays unconditionally unique, so the address remains reserved
until the row is hard-deleted.

## Consequences

**Positive**

- No new required infrastructure: databases already required for the service hold all auth state.
- A DB leak reveals neither usable refresh tokens nor usable OTP codes.
- Rotating refresh tokens make replay of a stolen token detectable as a revoked-token failure.
- Frontend and mobile clients can be built against explicit request/response shapes while SMS
  delivery is still a log line.
- `role` in the token means adding `admin` endpoints later needs no token format change.

**Negative / tradeoffs**

- Every login/refresh touches PostgreSQL; there is no stateless session cache.
- Lockout counters (`failed_login_attempts`, `locked_until`) live on the account row, so a
  distributed attacker can still lock a known account out for 15 minutes (a denial vector that
  per-IP limiting would reduce; deferred until Redis is guaranteed).
- LogSender means production misconfiguration silently loses codes instead of failing the boot.
- Handing a phone number to another person is not re-verifiable yet: phone is immutable after
  registration.
- The service is PostgreSQL-only at runtime. Freeing a deleted account's phone uses a partial unique
  index, and MySQL cannot express one; `NewDatabases` refuses a MySQL driver instead of silently
  keeping the number reserved.

**Neutral**

- The JWT cannot be revoked before expiry; revocation is only enforced at refresh time. A
  15-minute window is accepted for a voucher-selling product.
- `POST /users` and `PUT /users/{id}/password` are removed from HTTP, and the gRPC `CreateUser`
  RPC now falls through to `Unimplemented` because the stub could not be regenerated
  (`protoc` is unavailable in this environment).

## Alternatives considered

- **Opaque sessions in Redis** — rejected: Redis is optional in this template, so authentication
  would become a hard dependency that the default configuration cannot satisfy.
- **Passwordless OTP login** — rejected: every daily login would depend on SMS delivery cost and
  provider uptime, and an unreachable provider would lock every customer out.
- **Email-based identity kept as primary** — rejected: the product's customers do not have an
  email tied to the purchase, and the hotspot templates already key on phone numbers.
- **Argon2/bcrypt-hashed OTP codes** — rejected: codes expire in five minutes and are looked up by
  challenge row, so SHA-256 is sufficient and cheap; bcrypt cost would add nothing against a
  five-attempt budget.
