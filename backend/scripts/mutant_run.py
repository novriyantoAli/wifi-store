#!/usr/bin/env python3
"""Run test mutations against the working tree and report each verdict.

A test is evidence only once it can fail (`CODING_STANDARDS.md`, "A test is evidence
only once it can fail"): remove the rule the test covers, and that test must go red.
This runs one mutation at a time, restores the file from memory, and reports `RED`,
`GREEN`, `BUILD-FAIL`, or `ERROR` — so a mutation that does not compile and a run
that never reached a failing test are never counted as red.

A case list is a Python module that defines `CASES` and is run against `backend/`:

    from mutant_run import Case, SchemaCase

    CASES = [
        Case(
            label="repeat answers refunded",
            file="internal/application/order/service/order.service.go",
            old="Refunded: false}, nil",
            new="Refunded: true}, nil",
            package="./internal/application/order/service/",
            tests=["TestCancel_IsIdempotent"],
        ),
        SchemaCase(
            label="drop idx_orders_account_idempotency",
            object_name="idx_orders_account_idempotency",
            drop_sql='DROP INDEX "idx_orders_account_idempotency"',
            restore_sql='CREATE UNIQUE INDEX "idx_orders_account_idempotency" '
                        'ON "orders" ("account_id", "idempotency_key")',
            cleanup_sql="TRUNCATE TABLE orders RESTART IDENTITY CASCADE",
            package="./test/integration/",
            tests=["TestCheckout_ConcurrentIdempotencyPostgres"],
        ),
    ]

    python3 scripts/mutant_run.py /tmp/cases.py

Exit status is 0 only when every case is `RED` — that is the claim the script exists
to test. `GREEN` means the mutant did not turn its test red, `BUILD-FAIL` means the
mutation did not compile, `ERROR` means the run exited non-zero with no failing test
(a panic, a build the classifier missed, or a database failure), and `SKIP` means the
anchor matched zero or several times, so the case could not be applied as written.

A `SchemaCase` drops a real PostgreSQL object installed by the committed migrations
(row lock or unique index) through `TEST_POSTGRES_DSN`, runs its named test, and
restores the object in a `finally`. It needs `TEST_POSTGRES_DSN` pointing at a
disposable, migrated database (`make test-db NAME=<name>` prints one). `file_mutant`
optionally applies a file mutation while the object is missing.

Every anchor is checked against its file before any test runs: a `SKIP` is reported
for every offending case in one pass and the run stops there, so a stale anchor costs
one read instead of a full mutant sweep.

The file is restored from the bytes read before the mutation, not from `git`, so a
case can be run while other edits sit uncommitted in the tree. A restore that does not
match byte-for-byte aborts with the backup path printed.
"""

from __future__ import annotations

import os
import subprocess
import sys
import tempfile
from dataclasses import dataclass, field
from pathlib import Path

RED = "RED"
GREEN = "GREEN"
BUILD_FAIL = "BUILD-FAIL"
ERROR = "ERROR"
SKIP = "SKIP"

POSTGRES_DSN_ENV = "TEST_POSTGRES_DSN"


@dataclass
class Case:
    label: str
    file: str
    old: str
    new: str
    package: str
    tests: list[str] = field(default_factory=list)


@dataclass
class SchemaCase:
    label: str
    object_name: str
    drop_sql: str
    restore_sql: str
    cleanup_sql: str
    package: str
    tests: list[str] = field(default_factory=list)
    file_mutant: Case | None = None


@dataclass
class Result:
    case: Case | SchemaCase
    verdict: str
    detail: str = ""


SQL_HELPER = """package main

import (
	"database/sql"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	db, err := sql.Open("pgx", os.Args[1])
	if err != nil {
		panic(err)
	}
	defer db.Close()
	if _, err := db.Exec(os.Args[2]); err != nil {
		panic(err)
	}
}
"""


class _SqlClient:
    """Runs SQL against TEST_POSTGRES_DSN through a throwaway Go helper."""

    def __init__(self, dsn: str, workdir: Path) -> None:
        source = workdir / "main.go"
        binary = workdir / "sqlrun"
        source.write_text(SQL_HELPER)
        subprocess.run(["go", "build", "-o", str(binary), str(source)], check=True)
        self.dsn = dsn
        self.binary = binary

    def __call__(self, statement: str) -> None:
        subprocess.run([str(self.binary), self.dsn, statement], check=True)


def _test_pattern(tests: list[str]) -> str:
    if not tests:
        raise SystemExit("a case names at least one test")
    return "^(" + "|".join(tests) + ")$"


def _classify(out: str, returncode: int) -> tuple[str, str]:
    if "build failed" in out or "[build failed]" in out:
        return BUILD_FAIL, "mutation did not compile"
    failed = [line.strip() for line in out.splitlines() if line.strip().startswith("--- FAIL")]
    if returncode == 0:
        return GREEN, "mutant did not turn the test red"
    if failed:
        return RED, "; ".join(failed)
    return ERROR, "test exited non-zero without a failing test"


def _run_test(package: str, tests: list[str]) -> tuple[str, str]:
    proc = subprocess.run(
        ["go", "test", "-count=1", package, "-run", _test_pattern(tests)],
        capture_output=True, text=True,
    )
    return _classify(proc.stdout + proc.stderr, proc.returncode)


def _anchor_skip(case: Case) -> Result | None:
    occurrences = Path(case.file).read_text().count(case.old)
    if occurrences == 1:
        return None
    return Result(
        case, SKIP,
        f"anchor matched {occurrences} times; name a longer, unique passage",
    )


def _file_cases(cases: list[Case | SchemaCase]) -> list[Case]:
    mutants: list[Case] = []
    for case in cases:
        if isinstance(case, Case):
            mutants.append(case)
        elif case.file_mutant is not None:
            mutants.append(case.file_mutant)
    return mutants


def run_case(case: Case) -> Result:
    skip = _anchor_skip(case)
    if skip is not None:
        return skip
    path = Path(case.file)
    original = path.read_bytes()
    text = original.decode()

    backup = Path(tempfile.mkdtemp()) / path.name
    backup.write_bytes(original)
    try:
        path.write_text(text.replace(case.old, case.new, 1))
        verdict, detail = _run_test(case.package, case.tests)
    finally:
        path.write_bytes(original)
        if path.read_bytes() != original:
            raise SystemExit(
                f"{path} was not restored; the pre-mutation copy is at {backup}",
            )
    return Result(case, verdict, detail)


def _run_schema_case(case: SchemaCase, sql: _SqlClient | None) -> Result:
    if sql is None:
        raise SystemExit("a schema case requires the PostgreSQL SQL client")
    sql(
        f"DO $$ BEGIN IF to_regclass('{case.object_name}') IS NULL THEN "
        f"RAISE EXCEPTION 'missing schema object {case.object_name}'; END IF; END $$;"
    )
    sql(case.drop_sql)
    try:
        if case.file_mutant is not None:
            mutant = run_case(case.file_mutant)
            verdict, detail = mutant.verdict, mutant.detail
        else:
            verdict, detail = _run_test(case.package, case.tests)
    finally:
        sql(case.cleanup_sql)
        sql(case.restore_sql)
    return Result(case, verdict, detail)


def _report(results: list[Result]) -> None:
    width = max(len(result.case.label) for result in results)
    for result in results:
        tests = ", ".join(result.case.tests)
        print(f"{result.case.label:<{width}}  {result.verdict:<10}  {tests}")
        if result.verdict != RED or result.detail:
            print(f"{'':<{width}}  {result.detail}")


def run(cases: list[Case | SchemaCase]) -> int:
    unapplicable = [skip for skip in map(_anchor_skip, _file_cases(cases)) if skip is not None]
    if unapplicable:
        _report(unapplicable)
        print(
            f"{len(unapplicable)} of {len(cases)} anchor(s) could not be applied; "
            "no test was run",
            file=sys.stderr,
        )
        return 1

    schema_cases = [case for case in cases if isinstance(case, SchemaCase)]
    dsn = os.getenv(POSTGRES_DSN_ENV, "")
    if schema_cases and not dsn:
        print(
            f"{POSTGRES_DSN_ENV} is unset: point it at a disposable, migrated PostgreSQL "
            "for schema cases (make test-db NAME=<name> prints one)",
            file=sys.stderr,
        )
        return 2

    results: list[Result] = []
    with tempfile.TemporaryDirectory() as tmp:
        sql = _SqlClient(dsn, Path(tmp)) if schema_cases else None
        for case in cases:
            if isinstance(case, SchemaCase):
                results.append(_run_schema_case(case, sql))
            else:
                results.append(run_case(case))

    _report(results)
    unmet = [result for result in results if result.verdict != RED]
    if not unmet:
        print(f"all {len(results)} mutant(s) red")
        return 0
    print(f"{len(unmet)} of {len(results)} case(s) did not go red", file=sys.stderr)
    return 1


def _rebuild(entry: object) -> Case | SchemaCase:
    if hasattr(entry, "drop_sql"):
        mutant = getattr(entry, "file_mutant", None)
        return SchemaCase(
            label=entry.label, object_name=entry.object_name, drop_sql=entry.drop_sql,
            restore_sql=entry.restore_sql, cleanup_sql=entry.cleanup_sql,
            package=entry.package, tests=list(entry.tests),
            file_mutant=_rebuild(mutant) if mutant is not None else None,
        )
    if hasattr(entry, "file"):
        return Case(
            label=entry.label, file=entry.file, old=entry.old, new=entry.new,
            package=entry.package, tests=list(entry.tests),
        )
    raise AttributeError(f"unsupported case {entry!r}")


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    case_file = Path(argv[1])
    namespace: dict[str, object] = {
        "__name__": case_file.stem,
        "__file__": str(case_file.resolve()),
    }
    exec(compile(case_file.read_text(), str(case_file), "exec"), namespace)
    declared = namespace.get("CASES")
    if not isinstance(declared, list):
        print(f"{case_file} must define CASES = [Case(...), SchemaCase(...)]", file=sys.stderr)
        return 2
    try:
        # The case file imports `mutant_run`, which the interpreter also loads as
        # `__main__`; rebuilding each case keeps the two copies of the classes apart.
        cases = [_rebuild(entry) for entry in declared]
    except AttributeError as err:
        print(f"{case_file}: every entry must be a Case or SchemaCase: {err}", file=sys.stderr)
        return 2
    return run(cases)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
