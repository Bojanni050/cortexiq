-- +goose Up
-- The administrator's own account also reaches the default memoryspace. The
-- account package decides who may, so an account's token can name it now.
ALTER TABLE accounts ADD COLUMN admin BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE api_tokens DROP CONSTRAINT api_tokens_account_not_default;

-- +goose Down
DELETE FROM api_tokens WHERE account_id IS NOT NULL AND 'default' = ANY (memoryspaces);
ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_account_not_default
    CHECK (account_id IS NULL OR NOT ('default' = ANY (memoryspaces)));
ALTER TABLE accounts DROP COLUMN admin;
