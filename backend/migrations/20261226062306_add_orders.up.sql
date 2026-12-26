-- Auto-generated migration script
-- Generated at: 2026-12-26T06:23:06Z

-- create "order_events" table
CREATE TABLE "order_events" ("id" bigserial NOT NULL, "order_id" bigint NOT NULL, "status" character varying(20) NOT NULL, "note" character varying(500) NULL, "at" timestamptz NOT NULL, PRIMARY KEY ("id"));

-- create index "idx_order_events_at" to table: "order_events"
CREATE INDEX "idx_order_events_at" ON "order_events" ("at");

-- create index "idx_order_events_order_id" to table: "order_events"
CREATE INDEX "idx_order_events_order_id" ON "order_events" ("order_id");

-- create "orders" table
CREATE TABLE "orders" ("id" bigserial NOT NULL, "account_id" bigint NOT NULL, "provider_id" bigint NOT NULL, "product_id" bigint NOT NULL, "captive_session_id" character varying(32) NOT NULL, "base_price" bigint NOT NULL, "margin" bigint NOT NULL, "final_price" bigint NOT NULL, "status" character varying(20) NOT NULL DEFAULT 'paid', "idempotency_key" character varying(128) NOT NULL, "failure_kind" character varying(40) NULL, "created_at" timestamptz NULL, "updated_at" timestamptz NULL, PRIMARY KEY ("id"));

-- create index "idx_orders_account_id" to table: "orders"
CREATE INDEX "idx_orders_account_id" ON "orders" ("account_id");

-- create index "idx_orders_account_idempotency" to table: "orders"
CREATE UNIQUE INDEX "idx_orders_account_idempotency" ON "orders" ("account_id", "idempotency_key");

-- create index "idx_orders_captive_session_id" to table: "orders"
CREATE INDEX "idx_orders_captive_session_id" ON "orders" ("captive_session_id");

-- create index "idx_orders_product_id" to table: "orders"
CREATE INDEX "idx_orders_product_id" ON "orders" ("product_id");

-- create index "idx_orders_provider_id" to table: "orders"
CREATE INDEX "idx_orders_provider_id" ON "orders" ("provider_id");

