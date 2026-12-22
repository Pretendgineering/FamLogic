-- Timelines (S16, spec 06AM). A timeline is a reusable day laid out in blocks.
-- Edits are revisions with an effective instant, so changing the schedule while
-- a block is running leaves that block alone unless the editor says otherwise.

CREATE TABLE timelines (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    owner_id   TEXT NOT NULL REFERENCES memberships (id),
    name       TEXT NOT NULL,
    zone       TEXT NOT NULL,
    audience   TEXT NOT NULL CHECK (audience IN ('private', 'group')),
    created_at TEXT NOT NULL,
    retired_at TEXT
) STRICT;
CREATE INDEX timelines_by_group ON timelines (group_id, retired_at);

CREATE TABLE timeline_revisions (
    timeline_id    TEXT NOT NULL REFERENCES timelines (id) ON DELETE CASCADE,
    rev            INTEGER NOT NULL,
    effective_from TEXT NOT NULL,
    blocks         TEXT NOT NULL,   -- JSON array of blocks
    created_by     TEXT NOT NULL,
    created_at     TEXT NOT NULL,
    PRIMARY KEY (timeline_id, rev)
) STRICT;

-- Which timeline a person or a shared display follows on each weekday (0 is Monday).
CREATE TABLE timeline_assignments (
    group_id    TEXT NOT NULL REFERENCES groups (id),
    subject     TEXT NOT NULL,      -- a membership id, or "display:" and a name
    weekday     INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    timeline_id TEXT NOT NULL REFERENCES timelines (id),
    PRIMARY KEY (group_id, subject, weekday)
) STRICT;
