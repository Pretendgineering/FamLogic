-- Places a copy of each backup is sent to (spec 12.11, backup destinations,
-- IDEA-340). Each destination has its own schedule and retention. Transfer
-- and verification are recorded as separate outcomes: a copy that arrived but
-- could not be opened is not a good backup.
CREATE TABLE backup_destinations (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    kind             TEXT NOT NULL CHECK (kind IN ('directory')),
    path             TEXT NOT NULL,
    keep             INTEGER NOT NULL CHECK (keep BETWEEN 1 AND 365),
    every_hours      INTEGER NOT NULL CHECK (every_hours BETWEEN 1 AND 720),
    enabled          INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    created_at       TEXT NOT NULL,
    created_by       TEXT NOT NULL,
    last_attempt_at  TEXT,
    last_state       TEXT NOT NULL DEFAULT 'never' CHECK (last_state IN ('never', 'ok', 'unavailable', 'transfer_failed', 'verify_failed', 'waiting')),
    last_error       TEXT NOT NULL DEFAULT '',
    last_transfer_at TEXT,
    last_transfer_ok INTEGER,
    last_verify_at   TEXT,
    last_verify_ok   INTEGER,
    last_good_at     TEXT,
    last_file        TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;
