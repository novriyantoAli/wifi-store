-- Auto-generated migration script
-- Generated at: 2026-12-27T06:43:57Z

-- modify "orders" table
ALTER TABLE "orders" DROP COLUMN "failure_kind";

-- drop "credentials" table
DROP TABLE "credentials";

