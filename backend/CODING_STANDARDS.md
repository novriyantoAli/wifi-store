# Coding standards

The rules the review stage enforces that no script can settle. `make verify` covers what is
mechanical — formatting, vet, lint, tests, and the six drift checks. What is left is judgement, and
it lives here because the review agent reads this file and the implementer does not need it in
context.

Each rule names the case in this repo that produced it, so the reader can check the shape rather than
infer it.

## Where a rule lives

**Rule ownership.** A lifecycle or precondition rule belongs to the service; a repository applies the
precondition it is handed and holds no rule of its own. `ProviderRepository.Decide(ctx, provider, from)`
and `ProductPatch.StatusFrom` are the shape: the service decides against the state it read, the
repository writes only while that state still holds (ADR 0008).

**Moving a rule moves its records.** When a rule changes home — repository to service, `dto` to
handler — the contract, design, and ADR that described the old home change in the same commit. A
review round found ADR 0007 still saying a decision "writes only while the Provider is still
`pending`" after that rule had left the repository.

## Writes that miss

**Missed writes answer from the row.** A write that matches no row re-reads the row before answering:
`404` when it is gone, `409` when the precondition no longer holds, and a no-op when the row already
holds the requested state. One aggregate answers that way for every write on it.

**Precedence follows the request.** Body validation (`400`), then a field the operation refuses
(`403`), then the lookup (`404`). Say which order the code takes when a document states an outcome;
`API-CATALOG-002` carries a paragraph for exactly this.

**Driver semantics are a decision, not an `if`.** Anything whose meaning depends on what a driver
counts as an affected row is extracted as a pure function with a table test. `catalog.missOutcome`
exists because PostgreSQL and SQLite count matched rows while MySQL counts changed ones, so the
harness can never reach the case.

**A multi-column write is one statement.** When a patch carries facts together with a state change,
a lost state precondition drops the facts too. The miss outcome considers every column group the
statement carried, not just the state.

## One rule, one place

**A copy is a finding even while it agrees.** Two vocabularies for one condition, two constants for
one window, two mappers with different shapes: mark it even when both sites are currently correct,
because drift needs no announcement. The Storefront key window and the write-error mappers were both
found this way.

**A shared helper shares the whole decision.** Factoring the query but repeating the six-line
branch around it leaves the duplication in place. Prefer one function whose return value a caller
cannot misinterpret.

## Claims about the code

**Claims cite something checkable.** A document claim that names a test, a symbol, a file, or a
behaviour must resolve at the commit it cites. The task check resolves test names; the reviewer
resolves symbols and behaviour claims. A review round caught `TestProductUpdate_RejectsAdminMargin`
in `tasks.md` — a test that no commit ever defined — and an ADR claiming a column is "never stored"
while `products.margin_override` exists.

**Timeless voice.** Write the behaviour as it is, present tense. A claim written in the future tense
belongs in the plan, and the plan says which task owns it.

## Terms

**Terms come from `GLOSSARY.md`.** A new concept gets an entry, and every claim in an entry holds
against the code. A doc that needs a second word for a canonical term adds that word to `_Avoid_`
instead of using it.

## Client-visible change

**Every observable change traces back.** A new failure code, a field that is now refused, a status
that now answers differently: the contract records it in its Revision History with its compatibility
note, and it maps to a requirement or an acceptance criterion. Behaviour with no requirement behind
it is a finding regardless of how reasonable it is.

## Records

**An Accepted ADR is immutable.** Substance goes into a new ADR; the old one takes a status flip and
a cross-link. `scripts/adr-freeze-check.sh` enforces it.

**`tasks.md` carries execution and evidence, nothing else.** Rationale belongs in `design.md` or an
ADR. Evidence rows cite the commit that contains the thing they claim, and their Command is
`make verify` plus whatever else the round actually ran.

**A result names outcomes, not a count.** An evidence row says what passed — "`make check` passes",
"`go test -race ./...` ok" — and leaves out how many checks a target runs. The target owns that
number, so a document that restates it is wrong the next time a check is added; `tasks.md` claimed
"all four repo checks" while `make check` ran six.

**The Commit column is the row's state.** A `Result` reports what passed, and names a commit only for
what was verified against it; it does not name a second commit as the state the row describes. `E-10`
spent `20644d7` as "the state the round closes at" while three of its four proofs arrived later, so the
row described a tree that never contained them — and that sentence was added by a fix meant to make
the row more precise.

**A review round is one row.** The fixes a round produces, and the docs commit that closes it, are one
`E-xx` row: its Command is what that round ran, its Commit is the fix that round shipped, and its
Result names the mutants that round turned red. A round folded into its neighbour's row loses the
round it belongs to — `T-008` ran three rounds and recorded all three in `E-19` beside the ticket's
own verification, so no row said which proof arrived in which round, while `T-007`'s `E-10`–`E-18`
kept one round per row.

**A test is evidence only once it can fail.** Remove the rule the test covers and the test must go
red; until that has been seen, the test is a description of the code beside it. A round's `make
verify`, its CI, and the ticket's own verification command were all green over two tests that could
not fail: one compared two responses built from a single canned payload, the other asserted a count
on a table nothing in the diff could write. The reviewer asks which mutant turned each declared test
red, and the evidence row's Result names it — `T-013` plans the same move for the concurrency claims,
and `E-19` in `wifi-1-phone-auth` already records one.

**Drift a new check finds is its own commit.** When a guardrail turns up a pre-existing defect in
another spec or domain, fix it in a commit of its own and name it in the PR body, so the guardrail's
commit stays a guardrail. The first round of these checks caught a stale evidence citation in
`wifi-1-phone-auth` and folded the fix into a `chore` commit, where a reader would not look.

## Index upkeep

**Touch a package, check its REPO-MAP row.** `scripts/repo-map-check.sh` compares directories, so a
new file inside a listed package passes it silently. When a package gains or loses a file, its row in
the `CLAUDE.md` map still names what an agent should find there.
