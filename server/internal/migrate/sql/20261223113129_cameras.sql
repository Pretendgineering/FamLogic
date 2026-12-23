-- Household cameras (S33, spec 06AW), first piece: a registry of cameras a group's admin
-- adds, and per-person viewing grants. Additive: two new tables, nothing existing changes.
-- A camera's snapshot address lives here without any password; the optional username and
-- password are kept sealed and never leave the server. A viewing grant names one member
-- and one camera; being in the group, or an admin, grants nothing.

CREATE TABLE cameras (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    name          TEXT NOT NULL,
    snapshot_url  TEXT NOT NULL,
    host          TEXT NOT NULL,
    sealed_login  BLOB,
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    last_ok_at    TEXT,
    last_fail_at  TEXT
) STRICT;
CREATE INDEX cameras_by_group ON cameras (group_id);
CREATE INDEX cameras_by_host ON cameras (host);

CREATE TABLE camera_grants (
    camera_id     TEXT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    granted_by    TEXT NOT NULL,
    granted_at    TEXT NOT NULL,
    PRIMARY KEY (camera_id, membership_id)
) STRICT;
CREATE INDEX camera_grants_by_member ON camera_grants (membership_id);
