-- Auto-generated migration script
-- Generated at: 2026-12-27T06:43:57Z

-- modify "orders" table
ALTER TABLE "orders" ADD COLUMN "failure_kind" character varying(40) NULL;

-- create "credentials" table
CREATE TABLE "credentials" ("id" bigserial NOT NULL, "order_id" bigint NOT NULL, "provider_id" bigint NOT NULL, "username" character varying(64) NOT NULL, "password_ciphertext" character varying(512) NOT NULL, "profile_ref" character varying(64) NOT NULL, "bound_mac" character varying(17) NOT NULL, "acknowledged_at" timestamptz NULL, "closed_at" timestamptz NULL, "exhausted_at" timestamptz NULL, "attempts" bigint NOT NULL DEFAULT 0, "last_error" character varying(500) NULL, "next_attempt_at" timestamptz NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_credentials_order_id" to table: "credentials"
CREATE UNIQUE INDEX "idx_credentials_order_id" ON "credentials" ("order_id");

-- create index "idx_credentials_provider_id" to table: "credentials"
CREATE INDEX "idx_credentials_provider_id" ON "credentials" ("provider_id");

-- create index "idx_credentials_username" to table: "credentials"
CREATE UNIQUE INDEX "idx_credentials_username" ON "credentials" ("username");

