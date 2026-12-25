-- Auto-generated migration script
-- Generated at: 2026-12-24T21:32:50Z

-- create "products" table
CREATE TABLE "products" ("id" bigserial NOT NULL, "provider_id" bigint NOT NULL, "name" character varying(120) NOT NULL, "specifications" jsonb NOT NULL, "profile_ref" character varying(64) NOT NULL, "base_price" bigint NOT NULL, "margin_override" bigint NULL, "status" character varying(20) NOT NULL DEFAULT 'draft', "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_products_provider_id" to table: "products"
CREATE INDEX "idx_products_provider_id" ON "products" ("provider_id");

