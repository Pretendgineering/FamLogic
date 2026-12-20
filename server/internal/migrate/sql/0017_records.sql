-- The record store (spec 12.5): one envelope for everything people create.
-- Private and sensitive payloads are sealed; the envelope columns are plain.
CREATE TABLE records (
    id           TEXT PRIMARY KEY,
    group_id     TEXT NOT NULL REFERENCES groups (id),
    family       TEXT NOT NULL,
    schema       INTEGER NOT NULL,
    owner_id     TEXT NOT NULL REFERENCES memberships (id),
    created_by   TEXT NOT NULL REFERENCES memberships (id),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    revision     INTEGER NOT NULL,
    class        TEXT NOT NULL CHECK (class IN ('shared-ordinary', 'private', 'sensitive')),
    audience     TEXT NOT NULL,
    payload      BLOB NOT NULL,
    deleted_at   TEXT,
    deleted_by   TEXT REFERENCES memberships (id)
) STRICT;

CREATE INDEX records_by_group ON records (group_id, family);

CREATE TABLE record_revisions (
    record_id  TEXT NOT NULL REFERENCES records (id),
    revision   INTEGER NOT NULL,
    payload    BLOB NOT NULL,
    changed_by TEXT NOT NULL REFERENCES memberships (id),
    changed_at TEXT NOT NULL,
    PRIMARY KEY (record_id, revision)
) STRICT, WITHOUT ROWID;

-- A change id is used once, so replaying a request after an interruption
-- never makes a second change (DATA-02).
CREATE TABLE record_changes (
    change_id TEXT PRIMARY KEY,
    record_id TEXT NOT NULL REFERENCES records (id),
    revision  INTEGER NOT NULL,
    at        TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- Conflicting edits are kept for review, never silently lost (DATA-01).
CREATE TABLE record_conflicts (
    id            TEXT PRIMARY KEY,
    record_id     TEXT NOT NULL REFERENCES records (id),
    field         TEXT NOT NULL,
    base_revision INTEGER NOT NULL,
    kept          BLOB NOT NULL,
    rejected      BLOB NOT NULL,
    rejected_by   TEXT NOT NULL REFERENCES memberships (id),
    created_at    TEXT NOT NULL,
    resolved_at   TEXT,
    resolved_by   TEXT REFERENCES memberships (id)
) STRICT;

CREATE INDEX record_conflicts_open ON record_conflicts (record_id) WHERE resolved_at IS NULL;
