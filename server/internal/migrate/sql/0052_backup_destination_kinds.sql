-- Backup destinations beyond folders: SFTP and S3-compatible storage. SQLite
-- cannot change a CHECK, so the table is rebuilt. `config` holds the settings
-- that are not secret (host, port, user, region, bucket, the pinned host key);
-- `secret` holds the password, private key or access key sealed with the
-- server's keys, and is never sent to any client.
CREATE TABLE backup_destinations_new (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    kind             TEXT NOT NULL CHECK (kind IN ('directory', 'sftp', 's3')),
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
    last_file        TEXT NOT NULL DEFAULT '',
    config           TEXT NOT NULL DEFAULT '{}',
    secret           BLOB
) STRICT, WITHOUT ROWID;

INSERT INTO backup_destinations_new (id, name, kind, path, keep, every_hours, enabled, created_at, created_by, last_attempt_at, last_state, last_error, last_transfer_at, last_transfer_ok, last_verify_at, last_verify_ok, last_good_at, last_file)
SELECT id, name, kind, path, keep, every_hours, enabled, created_at, created_by, last_attempt_at, last_state, last_error, last_transfer_at, last_transfer_ok, last_verify_at, last_verify_ok, last_good_at, last_file FROM backup_destinations;

DROP TABLE backup_destinations;
ALTER TABLE backup_destinations_new RENAME TO backup_destinations;
