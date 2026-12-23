-- A soft-deleted account must stop reserving its phone number. The row stays for
-- history. Email intentionally keeps its unconditional unique index: the address
-- remains reserved until the row is hard-deleted.

-- drop index "idx_users_phone" from table: "users"
DROP INDEX "idx_users_phone";

-- create index "idx_users_phone" to table: "users"
CREATE UNIQUE INDEX "idx_users_phone" ON "users" ("phone") WHERE deleted_at IS NULL;
