-- Wrapped keys (spec 12.4). Nothing here is usable without the master key,
-- which lives on the separate key mount: every key is stored sealed.
CREATE TABLE group_keys (
    group_id      TEXT PRIMARY KEY,
    master_key_id TEXT NOT NULL,
    wrapped_kek   BLOB NOT NULL,
    created_at    TEXT NOT NULL
) STRICT;

CREATE TABLE data_keys (
    group_id    TEXT    NOT NULL,
    class       TEXT    NOT NULL,
    version     INTEGER NOT NULL,
    wrapped_key BLOB    NOT NULL,
    created_at  TEXT    NOT NULL,
    PRIMARY KEY (group_id, class, version)
) STRICT, WITHOUT ROWID;
