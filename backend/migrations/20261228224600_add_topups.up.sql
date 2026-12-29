-- Auto-generated migration script
-- Generated at: 2026-12-28T22:46:00Z

-- create "adjustments" table
CREATE TABLE "adjustments" ("id" bigserial NOT NULL, "account_id" bigint NOT NULL, "amount" bigint NOT NULL, "reason" character varying(300) NOT NULL, "actor_id" bigint NOT NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_adjustments_account_id" to table: "adjustments"
CREATE INDEX "idx_adjustments_account_id" ON "adjustments" ("account_id");

-- create "topups" table
CREATE TABLE "topups" ("id" bigserial NOT NULL, "reference" character varying(100) NOT NULL, "account_id" bigint NOT NULL, "idempotency_key" character varying(128) NOT NULL, "amount" bigint NOT NULL, "status" character varying(20) NOT NULL DEFAULT 'pending', "qr_string" text NOT NULL DEFAULT '', "expires_at" timestamptz NOT NULL, "paid_at" timestamptz NULL, "gateway_reference" character varying(128) NULL, "raw_payload" jsonb NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_topups_account_idempotency" to table: "topups"
CREATE UNIQUE INDEX "idx_topups_account_idempotency" ON "topups" ("account_id", "idempotency_key");

-- create index "idx_topups_gateway_reference" to table: "topups"
CREATE UNIQUE INDEX "idx_topups_gateway_reference" ON "topups" ("gateway_reference");

-- create index "idx_topups_reference" to table: "topups"
CREATE UNIQUE INDEX "idx_topups_reference" ON "topups" ("reference");

