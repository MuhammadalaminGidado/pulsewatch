ALTER TABLE monitors
    ADD COLUMN timeout_ms      INTEGER NOT NULL DEFAULT 10000 CHECK (timeout_ms BETWEEN 1000 AND 30000),
    ADD COLUMN last_checked_at TIMESTAMPTZ,
    ADD COLUMN next_check_at   TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX monitors_due_idx ON monitors (next_check_at) WHERE is_active;

CREATE TABLE check_logs (
    id               BIGSERIAL PRIMARY KEY,
    monitor_id       UUID NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    status_code      INTEGER,
    response_time_ms INTEGER NOT NULL,
    is_up            BOOLEAN NOT NULL,
    error            TEXT,
    checked_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX check_logs_monitor_checked_at_idx ON check_logs (monitor_id, checked_at DESC);
