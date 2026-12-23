-- The audit log (spec 02A, 02N, 12.5): append only, each row hashing the one before it. It holds facts about who did what with exceptional
-- authority, never the contents of what was opened. Rows are only ever added; the retention purge may remove the oldest ones, and the
-- anchor keeps the hash of the last removed row so the rest of the chain still checks.
CREATE TABLE audit_log (
    seq        INTEGER PRIMARY KEY AUTOINCREMENT,
    id         TEXT NOT NULL UNIQUE,
    at         TEXT NOT NULL,
    group_id   TEXT NOT NULL DEFAULT '',
    actor      TEXT NOT NULL DEFAULT '',
    subject    TEXT NOT NULL DEFAULT '',
    device_id  TEXT NOT NULL DEFAULT '',
    action     TEXT NOT NULL,
    target     TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT '',
    late       INTEGER NOT NULL DEFAULT 0,
    prev_hash  TEXT NOT NULL,
    hash       TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX audit_log_chain ON audit_log (prev_hash);
CREATE INDEX audit_log_by_subject ON audit_log (subject, at);
CREATE INDEX audit_log_by_actor ON audit_log (actor, at);

-- One row: the hash of the last row the retention purge removed, so the first remaining row still links to something.
CREATE TABLE audit_anchor (
    one       INTEGER PRIMARY KEY CHECK (one = 1),
    hash      TEXT NOT NULL,
    purged_to TEXT NOT NULL
) STRICT;
INSERT INTO audit_anchor (one, hash, purged_to) VALUES (1, '', '');

-- Set only inside the retention purge's own transaction, so nothing else can remove a row.
CREATE TABLE audit_purge_open (one INTEGER PRIMARY KEY CHECK (one = 1)) STRICT;

CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN SELECT RAISE(ABORT, 'the audit log is append only'); END;
CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
WHEN NOT EXISTS (SELECT 1 FROM audit_purge_open)
BEGIN SELECT RAISE(ABORT, 'the audit log is append only'); END;

-- Earlier partial logs are copied into audit_log by the server at start-up (it has to compute the hashes); this marks that done.
CREATE TABLE audit_imported (source TEXT PRIMARY KEY, at TEXT NOT NULL) STRICT;
