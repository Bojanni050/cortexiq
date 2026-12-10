-- +goose Up
-- A link that creates an account when it is used. Until then nothing exists but
-- this row: no account and no database. As with login links, only the hash of
-- the link is stored.
CREATE TABLE signup_links (
    hash       BYTEA       PRIMARY KEY,
    email      TEXT        NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE signup_links;
