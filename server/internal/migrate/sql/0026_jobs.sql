-- Durable jobs (spec 12.7, S13). A source is one recurring schedule owned by a
-- module (a chore, a routine, a timeline block, a retention task). A run is one
-- occurrence of it, keyed by the occurrence's wall-clock start in the
-- source's zone, so inserting it twice records it once. A run is claimed with
-- a lease, executed and settled; a crashed holder's lease simply expires.
CREATE TABLE job_sources (
    source_key    TEXT PRIMARY KEY,
    group_id      TEXT,
    kind          TEXT NOT NULL,
    start_local   TEXT NOT NULL,
    zone          TEXT NOT NULL,
    rule          TEXT,
    exdates       TEXT NOT NULL DEFAULT '[]',
    rdates        TEXT NOT NULL DEFAULT '[]',
    catch_up      TEXT NOT NULL CHECK (catch_up IN ('run_once', 'skip', 'run_all')),
    grace_seconds INTEGER NOT NULL CHECK (grace_seconds >= 0),
    enabled       INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    payload       TEXT NOT NULL DEFAULT '{}',
    cursor_utc    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
) STRICT, WITHOUT ROWID;

CREATE INDEX job_sources_group ON job_sources (group_id);

CREATE TABLE job_runs (
    source_key     TEXT NOT NULL REFERENCES job_sources (source_key) ON DELETE CASCADE,
    occurrence_key TEXT NOT NULL,
    start_utc      TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('pending', 'running', 'done', 'skipped', 'failed')),
    attempts       INTEGER NOT NULL DEFAULT 0,
    not_before     TEXT,
    lease_owner    TEXT,
    lease_until    TEXT,
    finished_at    TEXT,
    error          TEXT,
    PRIMARY KEY (source_key, occurrence_key)
) STRICT, WITHOUT ROWID;

CREATE INDEX job_runs_due ON job_runs (status, start_utc);
