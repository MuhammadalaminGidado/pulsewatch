-- Widen the check_logs lookup index so windowed rollups (uptime, avg, p50,
-- p95) and latest-check lookups can be answered by index-only scans instead
-- of fetching heap rows for every matching check.
DROP INDEX IF EXISTS check_logs_monitor_checked_at_idx;

CREATE INDEX check_logs_monitor_checked_at_idx
    ON check_logs (monitor_id, checked_at DESC)
    INCLUDE (is_up, response_time_ms);
