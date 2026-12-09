-- +goose Up
-- 'lapsed' is a hypothesis nothing has been heard about: set aside, not decided.
ALTER TABLE hypotheses DROP CONSTRAINT hypotheses_status_check;
ALTER TABLE hypotheses ADD CONSTRAINT hypotheses_status_check
    CHECK (status IN ('proposed', 'testing', 'corroborated', 'confirmed', 'rejected', 'lapsed'));

-- +goose Down
UPDATE hypotheses SET status = 'proposed' WHERE status = 'lapsed';
ALTER TABLE hypotheses DROP CONSTRAINT hypotheses_status_check;
ALTER TABLE hypotheses ADD CONSTRAINT hypotheses_status_check
    CHECK (status IN ('proposed', 'testing', 'corroborated', 'confirmed', 'rejected'));
