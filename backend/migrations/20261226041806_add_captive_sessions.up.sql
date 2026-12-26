-- Auto-generated migration script
-- Generated at: 2026-12-26T04:18:06Z

-- create "captive_sessions" table
CREATE TABLE "captive_sessions" ("id" character varying(32) NOT NULL, "provider_id" bigint NOT NULL, "portal_runtime" character varying(32) NOT NULL, "user_agent" character varying(512) NOT NULL DEFAULT '', "client_mac" character varying(17) NOT NULL, "client_ip" character varying(45) NOT NULL, "rebinds" bigint NOT NULL DEFAULT 0, "expires_at" timestamptz NOT NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_captive_sessions_expires_at" to table: "captive_sessions"
CREATE INDEX "idx_captive_sessions_expires_at" ON "captive_sessions" ("expires_at");

-- create index "idx_captive_sessions_provider_id" to table: "captive_sessions"
CREATE INDEX "idx_captive_sessions_provider_id" ON "captive_sessions" ("provider_id");

