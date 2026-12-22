-- Places (S19, spec 06H). A place is a named spot on the map: a circle (centre and radius) or a
-- polygon of corners. A shared place is the group's; a personal place is only its owner's.
-- Removing a place archives it, so alerts and history that name it keep making sense.

CREATE TABLE places (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    owner_id    TEXT NOT NULL REFERENCES memberships (id),
    audience    TEXT NOT NULL CHECK (audience IN ('private', 'group')),
    name        TEXT NOT NULL,
    icon        TEXT NOT NULL DEFAULT '',
    color       TEXT NOT NULL DEFAULT 'blue',
    shape       TEXT NOT NULL CHECK (shape IN ('circle', 'polygon')),
    lat         REAL NOT NULL,
    lng         REAL NOT NULL,
    radius_m    INTEGER NOT NULL DEFAULT 0,
    polygon     TEXT NOT NULL DEFAULT '[]',
    address     TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    archived_at TEXT
) STRICT;
CREATE INDEX places_by_group ON places (group_id, archived_at);
