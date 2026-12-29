CREATE TABLE monitor_snapshots (
    monitor_id   UUID PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
    payload      JSONB NOT NULL,
    refreshed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
