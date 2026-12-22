-- Vault bridge (S12, spec 02L). One row per mirrored note, with the content as
-- last written so an edit is read as a change from that base and merged with newer
-- changes (02M), so a rename moves the file without breaking its link to the record; a per-group editor identity that
-- external edits run as; and a review list for edits that were not applied.

CREATE TABLE vault_files (
    group_id   TEXT NOT NULL REFERENCES groups(id),
    record_id  TEXT NOT NULL,
    family     TEXT NOT NULL,
    path       TEXT NOT NULL,
    hash       TEXT NOT NULL,
    content    TEXT NOT NULL,
    revision   INTEGER NOT NULL,
    written_at TEXT NOT NULL,
    PRIMARY KEY (group_id, record_id)
) STRICT;
CREATE UNIQUE INDEX vault_files_path ON vault_files (path);

CREATE TABLE vault_settings (
    group_id          TEXT PRIMARY KEY REFERENCES groups(id),
    editor_account_id TEXT REFERENCES accounts(id),
    updated_at        TEXT NOT NULL
) STRICT;

CREATE TABLE vault_review (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups(id),
    record_id   TEXT NOT NULL,
    family      TEXT NOT NULL,
    path        TEXT NOT NULL,
    copy_path   TEXT NOT NULL,
    reason      TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    resolved_at TEXT
) STRICT;
CREATE INDEX vault_review_open ON vault_review (group_id) WHERE resolved_at IS NULL;
