-- Location sharing (S19, spec 06F). Sharing is each person's own setting in each group and is
-- off until they turn it on; joining a group never enables it. A position is kept only while its
-- owner is actively sharing, sealed at rest, and only the latest one: history is a separate grant.

CREATE TABLE location_sharing (
    membership_id TEXT PRIMARY KEY REFERENCES memberships (id),
    group_id      TEXT NOT NULL REFERENCES groups (id),
    enabled       INTEGER NOT NULL DEFAULT 0,
    audience      TEXT NOT NULL DEFAULT 'selected' CHECK (audience IN ('everyone', 'selected')),
    precision     TEXT NOT NULL DEFAULT 'approximate' CHECK (precision IN ('exact', 'approximate', 'city')),
    mode          TEXT NOT NULL DEFAULT 'indefinite' CHECK (mode IN ('indefinite', 'until')),
    until_at      TEXT NOT NULL DEFAULT '',
    history       INTEGER NOT NULL DEFAULT 0,
    paused_until  TEXT NOT NULL DEFAULT '',
    updated_at    TEXT NOT NULL
) STRICT;

CREATE TABLE location_viewers (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    viewer_id     TEXT NOT NULL REFERENCES memberships (id),
    PRIMARY KEY (membership_id, viewer_id)
) STRICT;

CREATE TABLE location_positions (
    membership_id TEXT PRIMARY KEY REFERENCES memberships (id),
    group_id      TEXT NOT NULL REFERENCES groups (id),
    sealed        BLOB NOT NULL,
    at            TEXT NOT NULL
) STRICT;
