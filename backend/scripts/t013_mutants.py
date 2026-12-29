#!/usr/bin/env python3
"""T-013 mutation check for the PostgreSQL concurrency proofs.

The row locks and unique indexes the three concurrency tests cover are installed
by the committed migrations (PostgreSQL never reads the GORM tags), so their
mutants drop the real database rule instead of editing an entity tag. This script
runs every mutant against TEST_POSTGRES_DSN and asserts that its named test goes
red:

  - drop the ledger `SELECT ... FOR UPDATE` clause -> TestWallet_DebitConcurrentPostgres
  - drop `idx_orders_account_idempotency` -> TestCheckout_ConcurrentIdempotencyPostgres
  - drop `idx_withdrawal_claims_ledger_entry_id` -> TestWithdrawal_ConcurrentClaimsPostgres
  - drop the withdrawal ledger lock *and* the claim index ->
    TestWithdrawal_ConcurrentClaimsPostgres

The withdrawal reservation has two independent guards, so the single-guard
mutants behave differently: dropping the row lock alone leaves the test green
because the claim index still refuses the second reservation, while dropping the
claim index alone is red through the test's claim-index phase. Dropping both is
red through the service race.

Run from backend/ with a disposable, migrated PostgreSQL:

    TEST_POSTGRES_DSN='...' python3 scripts/t013_mutants.py
"""

from __future__ import annotations

import os
import subprocess
import sys
import tempfile
from collections.abc import Callable
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from mutant_run import RED, Case, _classify, run_case  # noqa: E402

INTEGRATION_PKG = "./test/integration/"

ORDERS_INDEX = "idx_orders_account_idempotency"
ORDERS_INDEX_SQL = (
    'CREATE UNIQUE INDEX "idx_orders_account_idempotency" '
    'ON "orders" ("account_id", "idempotency_key")'
)
CLAIM_INDEX = "idx_withdrawal_claims_ledger_entry_id"
CLAIM_INDEX_SQL = (
    'CREATE UNIQUE INDEX "idx_withdrawal_claims_ledger_entry_id" '
    'ON "withdrawal_claims" ("ledger_entry_id")'
)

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


class SqlClient:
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


def run_test(test: str) -> tuple[str, str]:
    proc = subprocess.run(
        ["go", "test", "-count=1", INTEGRATION_PKG, "-run", f"^{test}$"],
        capture_output=True,
        text=True,
    )
    output = proc.stdout + proc.stderr
    verdict, detail = _classify(output, proc.returncode)
    # `_classify` answers RED for any non-zero exit; a build or connectivity
    # failure with no failing test is not evidence that the mutant went red.
    if verdict == RED and "--- FAIL" not in output:
        return "ERROR", detail
    return verdict, detail


def schema_case(
    sql: Callable[[str], None],
    label: str,
    test: str,
    index: str,
    cleanup: str,
    recreate: str,
    go_mutant: Case | None = None,
) -> tuple[str, str, str]:
    sql(
        f"DO $$ BEGIN IF to_regclass('{index}') IS NULL THEN "
        f"RAISE EXCEPTION 'missing index {index}'; END IF; END $$;"
    )
    sql(f'DROP INDEX "{index}"')
    try:
        if go_mutant is not None:
            result = run_case(go_mutant)
            verdict, detail = result.verdict, result.detail
        else:
            verdict, detail = run_test(test)
    finally:
        sql(cleanup)
        sql(recreate)
    return label, verdict, detail


def main() -> int:
    dsn = os.getenv("TEST_POSTGRES_DSN", "")
    if not dsn:
        print(
            "TEST_POSTGRES_DSN is required (same precondition as make test-integration-pg)",
            file=sys.stderr,
        )
        return 2

    results: list[tuple[str, str, str]] = []

    wallet_mutant = Case(
        label="drop the ledger FOR UPDATE row lock",
        file="internal/application/wallet/repository/wallet.repo.go",
        old='\tif r.db.Dialector.Name() != "sqlite" {',
        new='\tif r.db.Dialector.Name() == "sqlite" {',
        package=INTEGRATION_PKG,
        tests=["TestWallet_DebitConcurrentPostgres"],
    )
    result = run_case(wallet_mutant)
    results.append((wallet_mutant.label, result.verdict, result.detail))

    withdrawal_lock = Case(
        label="drop the withdrawal ledger row lock and the claim index",
        file="internal/application/settlement/service/settlement.service.go",
        old=(
            "\t\tif err := s.ledger.LockOwner(txCtx, owner); err != nil {\n"
            "\t\t\treturn response.NewInternalServerException(\n"
            '\t\t\t\t"failed to lock provider ledger").WithCause(err)\n'
            "\t\t}\n"
        ),
        new="",
        package=INTEGRATION_PKG,
        tests=["TestWithdrawal_ConcurrentClaimsPostgres"],
    )

    with tempfile.TemporaryDirectory() as tmp:
        sql = SqlClient(dsn, Path(tmp))
        results.append(
            schema_case(
                sql,
                "drop idx_orders_account_idempotency",
                "TestCheckout_ConcurrentIdempotencyPostgres",
                ORDERS_INDEX,
                "TRUNCATE TABLE orders RESTART IDENTITY CASCADE",
                ORDERS_INDEX_SQL,
            )
        )
        results.append(
            schema_case(
                sql,
                "drop idx_withdrawal_claims_ledger_entry_id",
                "TestWithdrawal_ConcurrentClaimsPostgres",
                CLAIM_INDEX,
                "TRUNCATE TABLE withdrawal_claims, withdrawals RESTART IDENTITY CASCADE",
                CLAIM_INDEX_SQL,
            )
        )
        results.append(
            schema_case(
                sql,
                "drop the withdrawal lock and the claim index",
                "TestWithdrawal_ConcurrentClaimsPostgres",
                CLAIM_INDEX,
                "TRUNCATE TABLE withdrawal_claims, withdrawals RESTART IDENTITY CASCADE",
                CLAIM_INDEX_SQL,
                go_mutant=withdrawal_lock,
            )
        )

    width = max(len(label) for label, _, _ in results)
    for label, verdict, detail in results:
        print(f"{label:<{width}}  {verdict:<10}  {detail}")
    unmet = [result for result in results if result[1] != RED]
    if unmet:
        print(f"{len(unmet)} of {len(results)} mutant(s) did not go red", file=sys.stderr)
        return 1
    print(f"all {len(results)} mutant(s) red")
    return 0


if __name__ == "__main__":
    sys.exit(main())
