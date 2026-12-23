-- Identifying at a shared screen (S24, spec 04B). A member's own PIN is kept as a salted
-- hash; wrong tries lock it for a few minutes. A screen is identified as at most one member at
-- a time, for a short idle period, and then goes back to its shared view.

CREATE TABLE member_pins (
    membership_id TEXT PRIMARY KEY REFERENCES memberships (id),
    salt          BLOB NOT NULL,
    hash          BLOB NOT NULL,
    updated_at    TEXT NOT NULL,
    failures      INTEGER NOT NULL DEFAULT 0,
    locked_until  TEXT
) STRICT;

CREATE TABLE display_identities (
    display_id    TEXT PRIMARY KEY,
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    started_at    TEXT NOT NULL,
    last_seen_at  TEXT NOT NULL,
    idle_seconds  INTEGER NOT NULL
) STRICT;
CREATE INDEX display_identities_by_member ON display_identities (membership_id);
