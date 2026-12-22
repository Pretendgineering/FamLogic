-- Progress Tracker (S26, spec 06AL). A tracker follows a number over time: a count that adds up
-- toward a target (minutes read), or a level compared with a target (a score, a weight).
-- Entries are dated and kept; removing a tracker archives it. A private tracker is only its
-- owner's; a group tracker is the group's, and entries may be added by anyone who can add.

CREATE TABLE progress_trackers (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    owner_id    TEXT NOT NULL REFERENCES memberships (id),
    name        TEXT NOT NULL,
    unit        TEXT NOT NULL DEFAULT '',
    kind        TEXT NOT NULL CHECK (kind IN ('count', 'level')),
    target      REAL,
    direction   TEXT NOT NULL CHECK (direction IN ('up', 'down')),
    deadline    TEXT NOT NULL DEFAULT '',
    audience    TEXT NOT NULL CHECK (audience IN ('private', 'group')),
    created_at  TEXT NOT NULL,
    archived_at TEXT
) STRICT;
CREATE INDEX progress_trackers_by_group ON progress_trackers (group_id, archived_at);

CREATE TABLE progress_entries (
    id         TEXT PRIMARY KEY,
    tracker_id TEXT NOT NULL REFERENCES progress_trackers (id) ON DELETE CASCADE,
    day        TEXT NOT NULL,
    value      REAL NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    by_member  TEXT NOT NULL,
    at         TEXT NOT NULL
) STRICT;
CREATE INDEX progress_entries_by_tracker ON progress_entries (tracker_id, day);
