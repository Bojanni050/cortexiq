-- +goose Up
-- API tokens made while the server runs, next to the ones in
-- CORTEXIQ_API_TOKENS. Only the hash of a secret is stored. As with the list of
-- memoryspaces, only the table in the main database is read.
CREATE TABLE api_tokens (
    id           BIGSERIAL   PRIMARY KEY,
    name         TEXT        NOT NULL,
    hash         BYTEA       NOT NULL UNIQUE,
    scope        TEXT        NOT NULL CHECK (scope IN ('rw', 'ro')),
    -- The first is where a call goes that names none; 'default' is the main one.
    memoryspaces TEXT[]      NOT NULL CHECK (cardinality(memoryspaces) > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at   TIMESTAMPTZ
);

-- +goose Down
DROP TABLE api_tokens;
