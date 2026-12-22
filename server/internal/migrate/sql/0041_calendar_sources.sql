-- Outside calendars (spec 06P "Outside calendars by .ics or webcal:// link"):
-- a read-only calendar kept up to date from a web address. The address is
-- often a secret in itself, so only people who manage the calendar see it.
CREATE TABLE calendar_sources (
    calendar_id     TEXT PRIMARY KEY,
    group_id        TEXT NOT NULL REFERENCES groups (id),
    account_id      TEXT NOT NULL REFERENCES accounts (id),
    url             TEXT NOT NULL,
    etag            TEXT NOT NULL DEFAULT '',
    modified        TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    last_checked_at TEXT,
    last_ok_at      TEXT,
    last_error      TEXT NOT NULL DEFAULT '',
    event_count     INTEGER NOT NULL DEFAULT 0,
    skipped         INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX calendar_sources_due ON calendar_sources (last_checked_at);
