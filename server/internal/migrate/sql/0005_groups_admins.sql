-- The smallest groups and admin tables that first-run setup needs. The groups
-- slice (S04) extends them.
CREATE TABLE groups (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    archived_at TEXT
) STRICT;

-- One membership per account per group. Membership IDs differ between groups
-- even for the same person.
CREATE TABLE memberships (
    id             TEXT PRIMARY KEY,
    group_id       TEXT NOT NULL REFERENCES groups (id),
    account_id     TEXT NOT NULL REFERENCES accounts (id),
    display_name   TEXT NOT NULL,
    is_group_admin INTEGER NOT NULL DEFAULT 0 CHECK (is_group_admin IN (0, 1)),
    created_at     TEXT NOT NULL,
    removed_at     TEXT,
    UNIQUE (group_id, account_id)
) STRICT;

CREATE INDEX memberships_by_account ON memberships (account_id);

CREATE TABLE server_admins (
    account_id TEXT PRIMARY KEY REFERENCES accounts (id),
    created_at TEXT NOT NULL,
    removed_at TEXT
) STRICT;
