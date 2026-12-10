-- +goose Up
-- People who sign in to the dashboard with a link sent by e-mail. As with the
-- list of memoryspaces, only the tables in the main database are read. Of the
-- link and the session only the hash is stored.
CREATE TABLE accounts (
    id          BIGSERIAL   PRIMARY KEY,
    email       TEXT        NOT NULL UNIQUE,
    -- An account never gets the default memoryspace: that one is the
    -- administrator's.
    memoryspace TEXT        NOT NULL UNIQUE CHECK (memoryspace NOT IN ('', 'default')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    disabled_at TIMESTAMPTZ
);

CREATE TABLE login_links (
    hash       BYTEA       PRIMARY KEY,
    account_id BIGINT      NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ
);

CREATE TABLE sessions (
    hash       BYTEA       PRIMARY KEY,
    account_id BIGINT      NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE sessions;
DROP TABLE login_links;
DROP TABLE accounts;
