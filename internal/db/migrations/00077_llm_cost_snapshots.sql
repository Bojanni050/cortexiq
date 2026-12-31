-- +goose Up
-- Time-stamped baselines of the cumulative reasoner_cost_total counter, written
-- every persist interval by the process that owns the counters (see
-- internal/observability/persist.go). The dashboard projects monthly and yearly
-- LLM spend from the change between a baseline and the live counter, because a
-- persisted counter's age is not the process uptime. Like metric_counters this
-- is deployment-wide state and is only maintained in the main database.
CREATE TABLE llm_cost_snapshots (
    recorded_at TIMESTAMPTZ      NOT NULL PRIMARY KEY,
    cost_total  DOUBLE PRECISION NOT NULL CHECK (cost_total >= 0)
);

-- +goose Down
DROP TABLE IF EXISTS llm_cost_snapshots;
