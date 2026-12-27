-- Auto-generated migration script
-- Generated at: 2026-12-27T17:22:21Z

-- create "withdrawal_claims" table
CREATE TABLE "withdrawal_claims" ("id" bigserial NOT NULL, "withdrawal_id" bigint NOT NULL, "ledger_entry_id" bigint NOT NULL, "created_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_withdrawal_claims_ledger_entry_id" to table: "withdrawal_claims"
CREATE UNIQUE INDEX "idx_withdrawal_claims_ledger_entry_id" ON "withdrawal_claims" ("ledger_entry_id");

-- create index "idx_withdrawal_claims_withdrawal_id" to table: "withdrawal_claims"
CREATE INDEX "idx_withdrawal_claims_withdrawal_id" ON "withdrawal_claims" ("withdrawal_id");

-- create "withdrawals" table
CREATE TABLE "withdrawals" ("id" bigserial NOT NULL, "provider_id" bigint NOT NULL, "amount" bigint NOT NULL, "status" character varying(20) NOT NULL DEFAULT 'requested', "requested_by" bigint NOT NULL, "decided_by" bigint NULL, "decided_at" timestamptz NULL, "idempotency_key" character varying(128) NOT NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_withdrawals_provider_id" to table: "withdrawals"
CREATE INDEX "idx_withdrawals_provider_id" ON "withdrawals" ("provider_id");

-- create index "idx_withdrawals_provider_idempotency" to table: "withdrawals"
CREATE UNIQUE INDEX "idx_withdrawals_provider_idempotency" ON "withdrawals" ("provider_id", "idempotency_key");

