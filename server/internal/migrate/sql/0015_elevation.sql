-- Server Admin elevation (ADM-03): one live elevation per session, with a
-- sliding 15-minute expiry, and an audit row for every private-record access
-- made under it.
CREATE TABLE elevations (
    session_id   TEXT PRIMARY KEY REFERENCES sessions (id),
    account_id   TEXT NOT NULL REFERENCES accounts (id),
    group_id     TEXT NOT NULL,
    started_at   TEXT NOT NULL,
    last_used_at TEXT NOT NULL
) STRICT;

CREATE TABLE elevation_events (
    id         TEXT PRIMARY KEY,
    account_id TEXT NOT NULL,
    device_id  TEXT NOT NULL,
    group_id   TEXT NOT NULL,
    event      TEXT NOT NULL CHECK (event IN ('started', 'ended', 'expired', 'refused')),
    at         TEXT NOT NULL
) STRICT;

CREATE TABLE private_access_audit (
    id                 TEXT PRIMARY KEY,
    actor_account_id   TEXT NOT NULL,
    subject_account_id TEXT NOT NULL,
    group_id           TEXT NOT NULL,
    record_id          TEXT NOT NULL,
    reason             TEXT NOT NULL,
    device_id          TEXT NOT NULL,
    at                 TEXT NOT NULL
) STRICT;

CREATE INDEX private_access_by_subject ON private_access_audit (subject_account_id, at);
