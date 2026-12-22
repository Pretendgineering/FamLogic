-- Routines (S15, spec 06X). A routine is a reusable bank entry with ordered steps.
-- A run is one person's pass through it; its steps are copied when it starts, so
-- editing the routine never changes a run in progress or one already finished.

CREATE TABLE routines (
    id              TEXT PRIMARY KEY,
    group_id        TEXT NOT NULL REFERENCES groups (id),
    title           TEXT NOT NULL,
    emoji           TEXT NOT NULL DEFAULT '',
    kind            TEXT NOT NULL CHECK (kind IN ('routine', 'reference')),  -- a reference has steps to read and no runs
    members         TEXT NOT NULL,                                          -- JSON array of membership ids
    start_local     TEXT NOT NULL DEFAULT '',                               -- empty: started by hand only
    zone            TEXT NOT NULL DEFAULT '',
    rule            TEXT NOT NULL DEFAULT '',
    ends_after_min  INTEGER NOT NULL DEFAULT 0 CHECK (ends_after_min BETWEEN 0 AND 10080),  -- 0: until the next start or closed by hand
    end_when_done   INTEGER NOT NULL DEFAULT 1 CHECK (end_when_done IN (0, 1)),
    carryover       INTEGER NOT NULL DEFAULT 0 CHECK (carryover IN (0, 1)),
    guided          INTEGER NOT NULL DEFAULT 0 CHECK (guided IN (0, 1)),
    retired_at      TEXT,
    created_by      TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
) STRICT;
CREATE INDEX routines_by_group ON routines (group_id, retired_at);

CREATE TABLE routine_steps (
    id            TEXT PRIMARY KEY,
    routine_id    TEXT NOT NULL REFERENCES routines (id) ON DELETE CASCADE,
    position      INTEGER NOT NULL CHECK (position >= 0),
    text          TEXT NOT NULL,
    picture       TEXT NOT NULL DEFAULT '',
    duration_kind TEXT NOT NULL DEFAULT 'none' CHECK (duration_kind IN ('none', 'suggested', 'minimum')),
    duration_secs INTEGER NOT NULL DEFAULT 0 CHECK (duration_secs BETWEEN 0 AND 86400),
    UNIQUE (routine_id, position)
) STRICT;

CREATE TABLE routine_runs (
    id           TEXT PRIMARY KEY,
    routine_id   TEXT NOT NULL REFERENCES routines (id),
    group_id     TEXT NOT NULL REFERENCES groups (id),
    member_id    TEXT NOT NULL REFERENCES memberships (id),
    run_key      TEXT NOT NULL,
    source       TEXT NOT NULL CHECK (source IN ('scheduled', 'manual', 'once')),
    title        TEXT NOT NULL,
    emoji        TEXT NOT NULL DEFAULT '',
    started_at   TEXT NOT NULL,
    ends_at      TEXT NOT NULL DEFAULT '',
    closed_at    TEXT NOT NULL DEFAULT '',
    close_reason TEXT NOT NULL DEFAULT '' CHECK (close_reason IN ('', 'scheduled_end', 'all_done', 'next_start', 'manual', 'left_place')),
    UNIQUE (routine_id, member_id, run_key)
) STRICT;
CREATE INDEX routine_runs_open ON routine_runs (group_id, member_id) WHERE closed_at = '';

CREATE TABLE routine_run_steps (
    run_id        TEXT NOT NULL REFERENCES routine_runs (id) ON DELETE CASCADE,
    position      INTEGER NOT NULL,
    step_id       TEXT NOT NULL,
    text          TEXT NOT NULL,
    picture       TEXT NOT NULL DEFAULT '',
    duration_kind TEXT NOT NULL DEFAULT 'none',
    duration_secs INTEGER NOT NULL DEFAULT 0,
    extra_secs    INTEGER NOT NULL DEFAULT 0,
    carried       INTEGER NOT NULL DEFAULT 0 CHECK (carried IN (0, 1)),   -- brought over from the last run
    missed_before INTEGER NOT NULL DEFAULT 0 CHECK (missed_before IN (0, 1)),  -- left undone last time
    done_at       TEXT NOT NULL DEFAULT '',
    done_by       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (run_id, position)
) STRICT;

CREATE TABLE routine_help (
    id         TEXT PRIMARY KEY,
    run_id     TEXT NOT NULL REFERENCES routine_runs (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    member_id  TEXT NOT NULL REFERENCES memberships (id),
    kind       TEXT NOT NULL CHECK (kind IN ('more_time', 'help')),
    created_at TEXT NOT NULL,
    answered_by TEXT NOT NULL DEFAULT '',
    answered_at TEXT NOT NULL DEFAULT '',
    extra_secs INTEGER NOT NULL DEFAULT 0
) STRICT;
-- One open request of a kind per step.
CREATE UNIQUE INDEX routine_help_open ON routine_help (run_id, position, kind) WHERE answered_at = '';
