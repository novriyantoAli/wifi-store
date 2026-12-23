-- Restore unconditional phone uniqueness. This fails if a soft-deleted account
-- and a live account already share a number, which is exactly the state the up
-- migration made legal.

-- drop index "idx_users_phone" from table: "users"
DROP INDEX "idx_users_phone";

-- create index "idx_users_phone" to table: "users"
CREATE UNIQUE INDEX "idx_users_phone" ON "users" ("phone");
