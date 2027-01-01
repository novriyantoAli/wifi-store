#!/usr/bin/env python3
"""T-013 mutation check for the PostgreSQL concurrency proofs.

The row locks and unique indexes the three concurrency tests cover are installed
by the committed migrations (PostgreSQL never reads the GORM tags), so their
mutants drop the real database rule instead of editing an entity tag. This case
file runs every mutant against TEST_POSTGRES_DSN and asserts that its named test
goes red:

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

Run from backend/ with a disposable, migrated PostgreSQL (`make test-db NAME=...`
creates one and prints the DSN line):

    TEST_POSTGRES_DSN='...' python3 scripts/mutant_run.py scripts/t013_mutants.py
    TEST_POSTGRES_DSN='...' python3 scripts/t013_mutants.py
"""

from __future__ import annotations

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from mutant_run import Case, SchemaCase  # noqa: E402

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
CLAIM_CLEANUP = "TRUNCATE TABLE withdrawal_claims, withdrawals RESTART IDENTITY CASCADE"

CASES = [
    Case(
        label="drop the ledger FOR UPDATE row lock",
        file="internal/application/wallet/repository/wallet.repo.go",
        old='\tif r.db.Dialector.Name() != "sqlite" {',
        new='\tif r.db.Dialector.Name() == "sqlite" {',
        package=INTEGRATION_PKG,
        tests=["TestWallet_DebitConcurrentPostgres"],
    ),
    SchemaCase(
        label="drop idx_orders_account_idempotency",
        object_name=ORDERS_INDEX,
        drop_sql=f'DROP INDEX "{ORDERS_INDEX}"',
        restore_sql=ORDERS_INDEX_SQL,
        cleanup_sql="TRUNCATE TABLE orders RESTART IDENTITY CASCADE",
        package=INTEGRATION_PKG,
        tests=["TestCheckout_ConcurrentIdempotencyPostgres"],
    ),
    SchemaCase(
        label="drop idx_withdrawal_claims_ledger_entry_id",
        object_name=CLAIM_INDEX,
        drop_sql=f'DROP INDEX "{CLAIM_INDEX}"',
        restore_sql=CLAIM_INDEX_SQL,
        cleanup_sql=CLAIM_CLEANUP,
        package=INTEGRATION_PKG,
        tests=["TestWithdrawal_ConcurrentClaimsPostgres"],
    ),
    SchemaCase(
        label="drop the withdrawal lock and the claim index",
        object_name=CLAIM_INDEX,
        drop_sql=f'DROP INDEX "{CLAIM_INDEX}"',
        restore_sql=CLAIM_INDEX_SQL,
        cleanup_sql=CLAIM_CLEANUP,
        package=INTEGRATION_PKG,
        tests=["TestWithdrawal_ConcurrentClaimsPostgres"],
        file_mutant=Case(
            label="drop the withdrawal ledger row lock",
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
        ),
    ),
]


if __name__ == "__main__":
    import mutant_run  # noqa: E402

    sys.exit(mutant_run.run(CASES))
