-- +goose Up
-- What an account uses, to hold it to its limits. Only the tables in the main
-- database are read.

-- Memories in this memoryspace, as counted at its last write.
ALTER TABLE account_memoryspaces ADD COLUMN memories BIGINT NOT NULL DEFAULT 0;

CREATE TABLE account_llm_usage (
    account_id BIGINT  NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    day        DATE    NOT NULL,
    calls      INTEGER NOT NULL,
    PRIMARY KEY (account_id, day)
);

-- +goose Down
DROP TABLE account_llm_usage;
ALTER TABLE account_memoryspaces DROP COLUMN memories;
