CREATE TABLE status_pages (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    slug       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX status_pages_user_id_idx ON status_pages (user_id);

CREATE TABLE status_page_monitors (
    status_page_id UUID NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    monitor_id     UUID NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    position       INTEGER NOT NULL DEFAULT 0,
    added_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (status_page_id, monitor_id)
);

CREATE INDEX status_page_monitors_monitor_idx ON status_page_monitors (monitor_id);

CREATE TABLE status_page_snapshots (
    status_page_id UUID PRIMARY KEY REFERENCES status_pages(id) ON DELETE CASCADE,
    payload        JSONB NOT NULL,
    refreshed_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
