# 0007. Let the catalog domain write the Admin-owned margin

- **Status**: Accepted
- **Date**: 2026-12-25
- **Deciders**: Engineering (implementation review of `T-003`)
- **Related ADRs**: [0006](0006-model-providers-as-an-aggregate-with-membership.md),
  [0004](0004-credit-provider-earnings-at-provisioning.md),
  [0008](0008-report-a-write-that-matched-nothing.md)

## Context

A Provider owns a default margin; a Product may override it; the price a Customer sees and the price
an Order stores are base price plus whichever margin applies. ADR 0006 puts the margin column on the
Provider aggregate and gives Admin the power to set it, and this specification's approved contract
gives the two Admin margin operations to the catalog domain (`API-CATALOG-003` sets the Provider
default, `API-CATALOG-004` sets the Product override).

That puts one domain's use case in front of another aggregate's column. The alternatives were to move
the operations into the Provider service, which would split a single pricing rule across two services
and make `API-CATALOG-003` a pass-through, or to duplicate the default onto each Product, which the
requirements forbid because a margin change must reach every Product without an override.

## Decision

The catalog domain owns both Admin margin operations and writes the Provider's margin column through
a single narrow repository method, `provider.repository.UpdateMargin`, which touches that column and
nothing else.

Every other write on both aggregates names its columns: the Provider decision writes only the decision
columns, the switches write only the two switch columns, and a Product patch writes only the fields its
request carried. Margin is written by exactly one path per aggregate, so no operation can revert a
margin it read before it wrote.

The cost is deliberate: the catalog depends on one column of another aggregate, and the invariant "a
Group's default margin is its own state" is enforced by convention plus narrow writes rather than by
an API on the Provider service.

## Consequences

**Positive**
- One pricing rule, one place (`catalog.service.priceOf`), for the Storefront, the product responses,
  and the Order snapshot.
- The Admin margin operations keep their contract paths and their authorisation; nothing becomes a
  pass-through service call.
- Narrow writes make the lost-update class impossible: a decision, a switch flip, a Provider edit, or
  a Product patch cannot carry a stale margin back over a newer one.

**Negative**
- A catalog change can now affect Provider-priced behaviour, so the two domains must be read together
  when margin semantics change.
- If the Provider service ever needs its own margin operation, it must call the same repository method
  rather than introduce a second writer.

## Alternatives considered

- **Move `API-CATALOG-003` into the Provider service.** Rejected: it separates the default from its
  per-Product override, and the pricing rule would then be reached through two services.
- **Duplicate the effective margin onto each Product at write time.** Rejected: a later change to the
  Provider default would not reach the Products that have no override, which is the behaviour
  `REQ-CATALOG-002` explicitly requires.
- **Keep `Save` on both aggregates and rely on serialised writes.** Rejected: the database is not
  serialised, and the loss is silent.
