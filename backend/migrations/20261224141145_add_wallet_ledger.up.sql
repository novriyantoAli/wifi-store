-- Auto-generated migration script
-- Generated at: 2026-12-24T14:11:45Z

-- create "ledger_entries" table
CREATE TABLE "ledger_entries" ("id" bigserial NOT NULL, "owner_type" character varying(20) NOT NULL, "owner_id" bigint NOT NULL, "kind" character varying(20) NOT NULL, "amount" bigint NOT NULL, "currency" character varying(3) NOT NULL DEFAULT 'IDR', "reference_type" character varying(40) NOT NULL, "reference_id" bigint NOT NULL, "available_at" timestamptz NULL, "actor_id" bigint NULL, "memo" character varying(500) NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_ledger_entries_owner_reference" to table: "ledger_entries"
CREATE UNIQUE INDEX "idx_ledger_entries_owner_reference" ON "ledger_entries" ("owner_type", "owner_id", "reference_type", "reference_id", "kind");

