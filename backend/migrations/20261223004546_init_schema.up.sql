-- Auto-generated migration script
-- Generated at: 2026-12-23T00:45:46Z

-- create "otp_challenges" table
CREATE TABLE "otp_challenges" ("id" bigserial NOT NULL, "phone" character varying(20) NOT NULL, "purpose" character varying(20) NOT NULL, "code_hash" character varying(64) NOT NULL, "attempts" bigint NOT NULL DEFAULT 0, "expires_at" timestamptz NOT NULL, "consumed_at" timestamptz NULL, "created_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_otp_challenges_phone" to table: "otp_challenges"
CREATE INDEX "idx_otp_challenges_phone" ON "otp_challenges" ("phone");

-- create "payments" table
CREATE TABLE "payments" ("id" bigserial NOT NULL, "amount" numeric NOT NULL, "currency" character varying(3) NOT NULL, "status" text NULL DEFAULT 'pending', "description" character varying(500) NULL, "user_id" bigint NOT NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_payments_deleted_at" to table: "payments"
CREATE INDEX "idx_payments_deleted_at" ON "payments" ("deleted_at");

-- create "refresh_tokens" table
CREATE TABLE "refresh_tokens" ("id" bigserial NOT NULL, "user_id" bigint NOT NULL, "token_hash" character varying(64) NOT NULL, "expires_at" timestamptz NOT NULL, "revoked_at" timestamptz NULL, "replaced_by_hash" character varying(64) NULL, "created_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_refresh_tokens_token_hash" to table: "refresh_tokens"
CREATE UNIQUE INDEX "idx_refresh_tokens_token_hash" ON "refresh_tokens" ("token_hash");

-- create index "idx_refresh_tokens_user_id" to table: "refresh_tokens"
CREATE INDEX "idx_refresh_tokens_user_id" ON "refresh_tokens" ("user_id");

-- create "users" table
CREATE TABLE "users" ("id" bigserial NOT NULL, "name" character varying(150) NOT NULL, "phone" character varying(20) NOT NULL, "email" character varying(255) NULL, "password" text NOT NULL, "role" character varying(20) NOT NULL DEFAULT 'customer', "status" character varying(20) NOT NULL DEFAULT 'pending', "failed_login_attempts" bigint NOT NULL DEFAULT 0, "locked_until" timestamptz NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, "deleted_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_users_deleted_at" to table: "users"
CREATE INDEX "idx_users_deleted_at" ON "users" ("deleted_at");

-- create index "idx_users_email" to table: "users"
CREATE UNIQUE INDEX "idx_users_email" ON "users" ("email");

-- create index "idx_users_phone" to table: "users"
CREATE UNIQUE INDEX "idx_users_phone" ON "users" ("phone");

