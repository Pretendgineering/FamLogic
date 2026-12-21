-- The notification outbox (spec 12.7): one row per recipient device. A row
-- holds a reference and a preview level, never record contents. Whether it is
-- delivered is decided again at send time.
CREATE TABLE outbox (
    id           TEXT PRIMARY KEY,
    group_id     TEXT NOT NULL,
    account_id   TEXT NOT NULL,
    device_id    TEXT NOT NULL REFERENCES devices (id),
    category     TEXT NOT NULL,
    record_ref   TEXT NOT NULL,
    preview      TEXT NOT NULL CHECK (preview IN ('full', 'sender', 'hidden')),
    priority     TEXT NOT NULL CHECK (priority IN ('normal', 'important', 'urgent')),
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    state        TEXT NOT NULL CHECK (state IN ('pending', 'delivered', 'suppressed', 'expired')),
    reason       TEXT NOT NULL DEFAULT '',
    settled_at   TEXT
) STRICT;

CREATE INDEX outbox_pending ON outbox (device_id, created_at) WHERE state = 'pending';
