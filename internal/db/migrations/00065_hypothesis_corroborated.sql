-- +goose Up
-- 'corroborated' is what the evidence check can reach on its own. 'confirmed'
-- stays reserved for an explicit confirmation by a human or an agent.
ALTER TABLE hypotheses DROP CONSTRAINT hypotheses_status_check;
ALTER TABLE hypotheses ADD CONSTRAINT hypotheses_status_check
    CHECK (status IN ('proposed', 'testing', 'corroborated', 'confirmed', 'rejected'));

-- +goose Down
UPDATE hypotheses SET status = 'testing' WHERE status = 'corroborated';
ALTER TABLE hypotheses DROP CONSTRAINT hypotheses_status_check;
ALTER TABLE hypotheses ADD CONSTRAINT hypotheses_status_check
    CHECK (status IN ('proposed', 'testing', 'confirmed', 'rejected'));
