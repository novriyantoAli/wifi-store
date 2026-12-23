# 0002. Context-carried transaction seam for multi-repository writes

- **Status**: Accepted
- **Date**: 2026-12-23
- **Deciders**: Engineering (code-review follow-up on C3)
- **Related ADRs**: [0001](0001-phone-otp-auth-and-jwt-tokens.md)

## Context

Repositories take `params.Params`, hold `*db.Database`, and call `r.db.WithContext(ctx)` on every
statement. That kept their signatures small, but it also meant every repository statement ran in its
own implicit transaction: a use case that writes across two repositories had no way to make the pair
atomic without threading a `tx` handle through every method signature.

The concrete failure was in registration. `POST /auth/register` evaluates its cooldown before any
write, so a *sequential* re-submit inside the cooldown cannot touch the account. Two *simultaneous*
requests could both pass that gate before either challenge existed; both then wrote the account, and
only the second one was rejected by the cooldown re-check inside `issueChallenge` — after its name,
email, and password had replaced the first caller's. A rejected request that still mutates a pending
account is an account-takeover path, not a cosmetic race.

Two shapes were available: push a transaction handle into repository signatures, or carry the
transaction in the `context.Context` that every repository method already takes.

## Decision

The database wrapper owns the transaction seam, and the registry is the context.

`*database.Database` implements `database.Transactor`:

```go
type Transactor interface {
	Transaction(ctx context.Context, fn func(ctx context.Context) error) error
}
```

`Transaction` opens a GORM transaction (or joins the ambient one if the context already carries it)
and stores the handle in the context it passes to `fn`. `Database.WithContext` — the method every
repository already funnels through — returns that handle when present and the plain session
otherwise. Two consequences follow:

- Repository interfaces are unchanged. A repository cannot accidentally write outside the
  transaction, because there is no second code path to call.
- Nesting is safe: an inner `Transaction` call joins the outer one, so helpers can wrap their own
  writes without knowing whether a caller already opened a boundary.

The seam is exposed through fx (`DatabaseResult.Transactor`) and injected into use cases that span
more than one repository. Registration and OTP resend use it: the account write and the challenge
insert commit together, and the cooldown re-check now runs inside the same transaction, so a
rejected attempt rolls its own write back. SMS delivery is deliberately *outside* the transaction —
the approved behavior is that a provider failure leaves the pending account and its challenge in
place so the customer can request a new code.

## Consequences

**Positive**

- Multi-repository writes are atomic without a transaction parameter leaking across the codebase.
- The rejected-register mutation is closed by construction rather than by ordering luck.
- Existing repositories, mocks, and tests keep their signatures; only use cases that need atomicity
  gain a dependency.
- Nested helpers compose: joining instead of erroring means a future domain can wrap a shared helper
  without knowing the boundary.

**Negative / tradeoffs**

- The seam is implicit. A reader of `s.users.Create(ctx, …)` cannot tell from that line whether it is
  inside a transaction; they must check how `ctx` was produced. The mitigation is the convention in
  `CLAUDE.md` and the `golang-ddd-domain` skill: services that need atomicity call
  `tx.Transaction`, and repositories never open their own.
- A transaction spans HTTP-handler latency only; nothing guards against a long-running `fn`. Keep the
  work inside it small, as registration does by moving delivery after commit.
- Tests that do not care about commit semantics need a passthrough `Transactor`
  (`passthroughTransactor` in the service tests), so the seam adds a small amount of test plumbing.
- Errors returned from inside `fn` must be domain errors, because they are mapped by
  `response.FromError` after the boundary; wrapping them in transport errors inside the closure would
  lose the stable result code.

**Neutral**

- The database is still the only state store; no outbox or saga machinery is implied.
- Delivery outside the transaction means a stored-but-unsent code is possible on provider failure.
  That is the approved behavior (a `502` with the pending account intact), not a leak.

## Alternatives considered

- **Thread a `*gorm.DB`/`Tx` parameter through repository methods** — rejected: every call site, mock,
  and test changes, and each repository gains a second entry point that a future caller can forget to
  use.
- **Per-phone in-process mutex** — rejected: it only serializes within one process, so it fails the
  moment the service runs more than one replica, and it hides the real invariant in process state.
- **Optimistic `UPDATE … WHERE updated_at = ?` on the account row** — viable and smaller, but it
  closes only the register write; a second multi-repository use case would need its own bespoke
  conditional update. The transaction seam is the general fix and also covers challenge insertion.
- **Do nothing and document the race** — rejected: a rejected request mutating credentials is an
  account-takeover path.
