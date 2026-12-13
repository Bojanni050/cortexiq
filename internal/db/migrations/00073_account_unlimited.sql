-- +goose Up
-- An account the administrator has lifted the limits of. Only the table in the
-- main database is read.
ALTER TABLE accounts ADD COLUMN unlimited BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE accounts DROP COLUMN unlimited;
