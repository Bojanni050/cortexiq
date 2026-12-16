-- +goose Up
-- The Postgres server a memoryspace's database lives on, as "host" or
-- "host:port". Empty means the server of the main database. The credentials are
-- those of CORTEXIQ_STORE_DSN on every server.
ALTER TABLE memoryspaces ADD COLUMN host TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE memoryspaces DROP COLUMN host;
