# Mutants

`CODING_STANDARDS.md` makes a test evidence only once it can fail: remove the rule the test covers,
and the test must go red. The reviewer then asks which mutant turned each declared test red, and the
evidence row's `Result` names it. `scripts/mutant_run.py` runs that experiment safely.

## A case file

A case names one exact edit, the package, and the tests the edit should turn red:

```python
from mutant_run import Case

CASES = [
    Case(
        label="repeat answers refunded",
        file="internal/application/order/service/order.service.go",
        old="return &dto.CancelResponse{OrderResponse: *res, Refunded: false}, nil",
        new="return &dto.CancelResponse{OrderResponse: *res, Refunded: true}, nil",
        package="./internal/application/order/service/",
        tests=["TestCancel_IsIdempotent"],
    ),
]
```

Run it from `backend/`: `python3 scripts/mutant_run.py /tmp/cases.py`. Keep the case file out of the
tree unless the mutation is worth repeating on every run.

## A mutant weakens the rule

A red mutant is evidence only when the mutation removes, weakens, or inverts the rule the test
covers: the input the rule refused is admitted, or the input it admitted is refused. Forcing the
whole branch (for example `if req.Amount < min || req.Amount > max || true`) proves only that the
test rejects everything; it is a `RED` that says nothing about the boundary. When disabling an `if`
leaves declared variables unused and the build fails, rewrite the condition so the operands are
still read (`if min > max`) rather than adding a forced clause.

## Verdicts

| Verdict | Meaning | What it says about the test |
|---|---|---|
| `RED` | at least one named test failed | the test can fail on this rule, so it can be evidence |
| `GREEN` | every named test passed | the test is blind to this rule, or the mutant missed the rule — one of the two is a finding |
| `BUILD-FAIL` | the mutation did not compile | nothing was tested; fix the mutant and run it again |
| `ERROR` | the run exited non-zero with no failing test | a build the classifier missed, a panic, or a database failure; nothing proved the rule was removed |
| `SKIP` | the `old` passage matched zero or several times | the case as written names no single site; lengthen the anchor |

The script exits `0` only when every case is `RED`, and prints the failing test for each, so a green
or uncompiled case cannot pass as evidence by being in the list.

## Safety

The file is restored from the bytes read before the mutation, not from `git`, so a case can run while
other edits are uncommitted; a restore that does not match byte-for-byte aborts and prints the
pre-mutation copy. One case runs at a time, and each edit must match exactly once — a second match
would mutate code the case did not name.

## PostgreSQL schema mutants

A PostgreSQL test runs against the committed migrations, not the GORM entity tags,
so a row lock or unique index cannot be removed by editing an entity. For those
rules use `SchemaCase` in the same `CASES` list: it drops the real database object
named by `TEST_POSTGRES_DSN`, runs the named test, and restores the object in a
`finally`. `file_mutant` applies a file mutation while the object is missing, for a
rule whose two guards must both be removed. `scripts/t013_mutants.py` is the worked
example; `make test-db NAME=<name>` creates and migrates the disposable database
and prints the `TEST_POSTGRES_DSN` line.

```python
SchemaCase(
    label="drop idx_orders_account_idempotency",
    object_name="idx_orders_account_idempotency",
    drop_sql='DROP INDEX "idx_orders_account_idempotency"',
    restore_sql='CREATE UNIQUE INDEX "idx_orders_account_idempotency" '
                'ON "orders" ("account_id", "idempotency_key")',
    cleanup_sql="TRUNCATE TABLE orders RESTART IDENTITY CASCADE",
    package="./test/integration/",
    tests=["TestCheckout_ConcurrentIdempotencyPostgres"],
)
```
