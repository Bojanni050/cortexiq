-- +goose Up
-- An account can own several memoryspaces and make its own API tokens. The one
-- in accounts.memoryspace stays the one a sign-in opens.
CREATE TABLE account_memoryspaces (
    memoryspace TEXT        PRIMARY KEY CHECK (memoryspace NOT IN ('', 'default')),
    account_id  BIGINT      NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    -- What the owner calls it. The memoryspace name itself is random.
    label       TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (account_id, label)
);

INSERT INTO account_memoryspaces (memoryspace, account_id, label, created_at)
SELECT memoryspace, id, 'main', created_at FROM accounts;

-- NULL is a token the administrator made. An account's token can never reach the
-- default memoryspace.
ALTER TABLE api_tokens
    ADD COLUMN account_id BIGINT REFERENCES accounts(id) ON DELETE CASCADE,
    ADD CONSTRAINT api_tokens_account_not_default
        CHECK (account_id IS NULL OR NOT ('default' = ANY (memoryspaces)));

-- +goose Down
ALTER TABLE api_tokens DROP CONSTRAINT api_tokens_account_not_default, DROP COLUMN account_id;
DROP TABLE account_memoryspaces;
