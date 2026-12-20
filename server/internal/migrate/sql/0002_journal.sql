-- The per-group journal. Entries name what changed, never the contents:
-- readers fetch records under their own authority (spec 12.6).
CREATE TABLE journal_heads (
    group_id TEXT PRIMARY KEY,
    seq      INTEGER NOT NULL
) STRICT;

CREATE TABLE journal (
    group_id   TEXT    NOT NULL,
    seq        INTEGER NOT NULL,
    kind       TEXT    NOT NULL,
    record_ref TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (group_id, seq)
) STRICT, WITHOUT ROWID;
