-- Timers and stopwatches (S16, spec Q09). The server holds the truth as instants,
-- so a restart, a second device or an offline phone all read the same state.
-- Expiry only marks a timer done: it never completes a task, step or check-in.

CREATE TABLE timers (
    id              TEXT PRIMARY KEY,
    group_id        TEXT NOT NULL REFERENCES groups (id),
    owner_id        TEXT NOT NULL REFERENCES memberships (id),
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('timer', 'stopwatch')),
    audience        TEXT NOT NULL CHECK (audience IN ('private', 'group')),  -- group: everyone with the view grant sees it
    duration_secs   INTEGER NOT NULL DEFAULT 0 CHECK (duration_secs BETWEEN 0 AND 604800),
    sound           TEXT NOT NULL DEFAULT '',
    state           TEXT NOT NULL CHECK (state IN ('idle', 'running', 'paused', 'done', 'cancelled')),
    started_at      TEXT NOT NULL DEFAULT '',   -- when the current run began
    ends_at         TEXT NOT NULL DEFAULT '',   -- a running timer's end instant
    remaining_secs  INTEGER NOT NULL DEFAULT 0, -- what is left while idle or paused
    elapsed_ms      INTEGER NOT NULL DEFAULT 0, -- a stopwatch's time before the current run
    paused_by_tool  INTEGER NOT NULL DEFAULT 0 CHECK (paused_by_tool IN (0, 1)),
    targets         TEXT NOT NULL DEFAULT '[]', -- membership ids to alert
    source_ref      TEXT NOT NULL DEFAULT '',   -- private: what it was started for; shown to the owner only
    next_id         TEXT NOT NULL DEFAULT '',   -- a timer that starts when this one ends
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    finished_at     TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX timers_by_group ON timers (group_id, state);
CREATE INDEX timers_running ON timers (state, ends_at) WHERE state = 'running';

CREATE TABLE timer_shares (
    timer_id      TEXT NOT NULL REFERENCES timers (id) ON DELETE CASCADE,
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    level         TEXT NOT NULL CHECK (level IN ('view', 'manage')),
    PRIMARY KEY (timer_id, membership_id)
) STRICT;

CREATE TABLE stopwatch_laps (
    timer_id TEXT NOT NULL REFERENCES timers (id) ON DELETE CASCADE,
    n        INTEGER NOT NULL,
    at_ms    INTEGER NOT NULL,   -- total elapsed at the lap
    split_ms INTEGER NOT NULL,   -- since the previous lap
    PRIMARY KEY (timer_id, n)
) STRICT;

CREATE TABLE timer_results (
    id         TEXT PRIMARY KEY,
    timer_id   TEXT NOT NULL REFERENCES timers (id) ON DELETE CASCADE,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    saved_by   TEXT NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    total_ms   INTEGER NOT NULL,
    laps       TEXT NOT NULL DEFAULT '[]',
    saved_at   TEXT NOT NULL
) STRICT;

CREATE TABLE timer_presets (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    owner_id      TEXT NOT NULL REFERENCES memberships (id),
    name          TEXT NOT NULL,
    duration_secs INTEGER NOT NULL CHECK (duration_secs BETWEEN 1 AND 604800),
    sound         TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
) STRICT;
