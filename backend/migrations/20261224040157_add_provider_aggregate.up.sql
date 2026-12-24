-- Auto-generated migration script
-- Generated at: 2026-12-24T04:01:57Z

-- create "provider_members" table
CREATE TABLE "provider_members" ("id" bigserial NOT NULL, "provider_id" bigint NOT NULL, "user_id" bigint NOT NULL, "created_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_member_provider_user" to table: "provider_members"
CREATE UNIQUE INDEX "idx_member_provider_user" ON "provider_members" ("provider_id", "user_id");

-- create index "idx_member_user_id" to table: "provider_members"
CREATE UNIQUE INDEX "idx_member_user_id" ON "provider_members" ("user_id");

-- create index "idx_provider_members_provider_id" to table: "provider_members"
CREATE INDEX "idx_provider_members_provider_id" ON "provider_members" ("provider_id");

-- create "providers" table
CREATE TABLE "providers" ("id" bigserial NOT NULL, "key" character varying(80) NOT NULL, "name" character varying(150) NOT NULL, "legal_name" character varying(150) NOT NULL, "status" character varying(20) NOT NULL DEFAULT 'pending', "owner_user_id" bigint NOT NULL, "bank_name" character varying(100) NOT NULL, "bank_account_number" character varying(34) NOT NULL, "bank_account_holder" character varying(150) NOT NULL, "contact_phone" character varying(20) NOT NULL, "adapter_kind" character varying(20) NOT NULL, "adapter_endpoint" text NULL, "adapter_certificate_fingerprint" character varying(128) NULL, "provisioning_token_hash" character varying(64) NULL, "margin" bigint NOT NULL DEFAULT 0, "sales_suspended" boolean NOT NULL DEFAULT false, "settlement_frozen" boolean NOT NULL DEFAULT false, "rejection_reason" character varying(500) NULL, "decided_by" bigint NULL, "decided_at" timestamptz NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_providers_key" to table: "providers"
CREATE UNIQUE INDEX "idx_providers_key" ON "providers" ("key");

-- create index "idx_providers_name_active" to table: "providers"
CREATE UNIQUE INDEX "idx_providers_name_active" ON "providers" ("name") WHERE ((status)::text <> 'rejected'::text);

-- create index "idx_providers_owner_active" to table: "providers"
CREATE UNIQUE INDEX "idx_providers_owner_active" ON "providers" ("owner_user_id") WHERE ((status)::text <> 'rejected'::text);

-- create index "idx_providers_provisioning_token_hash" to table: "providers"
CREATE UNIQUE INDEX "idx_providers_provisioning_token_hash" ON "providers" ("provisioning_token_hash");

