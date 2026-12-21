-- Chores (S14, spec 06W): settings on a recurring task, one row per occurrence,
-- and completions kept apart so that a retry, a replay or a second device can
-- never complete the same occurrence twice.

CREATE TABLE chore_settings (
    chore_id            TEXT PRIMARY KEY,             -- the task record
    group_id            TEXT NOT NULL REFERENCES groups (id),
    mode                TEXT NOT NULL CHECK (mode IN ('fixed', 'individual', 'shared', 'collaborative', 'open', 'random', 'rotating')),
    members             TEXT NOT NULL,                -- JSON array of membership ids: who may do it, or the rotation order
    zone                TEXT NOT NULL,                -- IANA zone the schedule is written in
    start               TEXT NOT NULL,                -- wall-clock start of the first occurrence
    rule                TEXT NOT NULL,                -- RFC 5545 rule (06T recurrence)
    opens_before_min    INTEGER NOT NULL DEFAULT 0,   -- how long before its start an occurrence can be done
    due_after_min       INTEGER NOT NULL DEFAULT 1440,-- how long after its start it counts as missed
    retired_at          TEXT,
    created_by          TEXT NOT NULL REFERENCES memberships (id),
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL
) STRICT;

CREATE TABLE chore_occurrences (
    id              TEXT PRIMARY KEY,
    chore_id        TEXT NOT NULL REFERENCES chore_settings (chore_id),
    group_id        TEXT NOT NULL REFERENCES groups (id),
    occurrence_key  TEXT NOT NULL,                    -- the jobs engine's key: the wall-clock start in the zone
    assignee        TEXT NOT NULL DEFAULT '',         -- membership id, or '' when nobody is named
    starts_at       TEXT NOT NULL,
    due_at          TEXT NOT NULL,
    status          TEXT NOT NULL CHECK (status IN ('open', 'completed', 'skipped', 'missed')),
    status_at       TEXT NOT NULL,
    UNIQUE (chore_id, occurrence_key, assignee)
) STRICT;

CREATE INDEX chore_occurrences_open ON chore_occurrences (group_id, status, due_at);

CREATE TABLE chore_completions (
    id            TEXT PRIMARY KEY,
    occurrence_id TEXT NOT NULL REFERENCES chore_occurrences (id),
    performers    TEXT NOT NULL,                      -- JSON array of membership ids who did the work
    recorded_by   TEXT NOT NULL REFERENCES memberships (id),
    note          TEXT NOT NULL DEFAULT '',
    change_id     TEXT NOT NULL,
    completed_at  TEXT NOT NULL,
    undone_at     TEXT,
    undone_by     TEXT REFERENCES memberships (id),
    UNIQUE (occurrence_id, change_id)
) STRICT;

-- At most one completion of an occurrence counts at a time.
CREATE UNIQUE INDEX chore_completions_one_live ON chore_completions (occurrence_id) WHERE undone_at IS NULL;

CREATE TABLE chore_history (
    occurrence_id TEXT NOT NULL REFERENCES chore_occurrences (id),
    seq           INTEGER NOT NULL,
    at            TEXT NOT NULL,
    by            TEXT NOT NULL,                      -- membership id, or 'system'
    action        TEXT NOT NULL,                      -- created, completed, undone, skipped, missed
    note          TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (occurrence_id, seq)
) STRICT;
