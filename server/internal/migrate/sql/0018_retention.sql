-- Server Admin retention settings (02N): how long deleted records, previous
-- versions and administrative audit history are kept. Independent of backups.
-- A missing row means the default.
CREATE TABLE retention_settings (
    category   TEXT PRIMARY KEY CHECK (category IN ('deleted_records', 'versions', 'audit')),
    days       INTEGER NOT NULL CHECK (days BETWEEN 1 AND 3650),
    changed_by TEXT NOT NULL,
    changed_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;
