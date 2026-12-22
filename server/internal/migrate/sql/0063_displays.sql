-- Family Display (S24, spec 06AX, 04A). A display profile is a named, editable
-- set of pages, rotation, schedule, dimming and Timeline bar that a shared
-- screen shows. A registered display is one shared screen with its own
-- permissions for an unidentified viewer, independent of any account.

CREATE TABLE display_profiles (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    name        TEXT NOT NULL,
    version     INTEGER NOT NULL,
    body        TEXT NOT NULL,   -- JSON: orientation, text scale, pages, rotation, schedule, dimming, timeline bar
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    retired_at  TEXT
) STRICT;
CREATE INDEX display_profiles_by_group ON display_profiles (group_id, retired_at);

CREATE TABLE displays (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    name        TEXT NOT NULL,
    room        TEXT NOT NULL DEFAULT '',
    profile_id  TEXT REFERENCES display_profiles (id),
    viewer      TEXT NOT NULL,   -- JSON: what an unidentified person at this screen may see and do
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    retired_at  TEXT
) STRICT;
CREATE INDEX displays_by_group ON displays (group_id, retired_at);
