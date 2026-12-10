-- +goose Up
-- The list of memoryspaces besides the default one. Only the table in the main
-- database is read; a memoryspace's own database has it too (every database runs
-- the same migrations) and leaves it empty.
CREATE TABLE memoryspaces (
    name       TEXT        PRIMARY KEY,
    database   TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE memoryspaces;
