CREATE TABLE incidents (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    monitor_id  UUID NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    started_at  TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    summary     TEXT NOT NULL
);

CREATE INDEX incidents_monitor_started_idx ON incidents (monitor_id, started_at DESC);
CREATE UNIQUE INDEX incidents_one_open_per_monitor_idx ON incidents (monitor_id) WHERE resolved_at IS NULL;
