-- Auto-generated migration script
-- Generated at: 2026-12-27T08:14:23Z

-- create index "idx_credentials_created_at" to table: "credentials"
CREATE INDEX "idx_credentials_created_at" ON "credentials" ("created_at");

-- create index "idx_credentials_next_attempt_at" to table: "credentials"
CREATE INDEX "idx_credentials_next_attempt_at" ON "credentials" ("next_attempt_at");

