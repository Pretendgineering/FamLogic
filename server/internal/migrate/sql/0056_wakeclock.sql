-- Wake Up Clock (S16, spec 06AN). An adult sets, per child, when it is time to
-- stay in bed, nearly time and time to get up. The server works out the state.

CREATE TABLE wake_schedules (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    subject_id  TEXT NOT NULL REFERENCES memberships (id),
    label       TEXT NOT NULL,
    icon        TEXT NOT NULL,
    color       TEXT NOT NULL,
    home_zone   TEXT NOT NULL,
    travel_zone TEXT NOT NULL DEFAULT '',   -- empty when travel mode is off
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    retired_at  TEXT
) STRICT;
CREATE INDEX wake_schedules_by_group ON wake_schedules (group_id, retired_at);

-- Minutes after midnight for each weekday (0 is Monday).
CREATE TABLE wake_days (
    schedule_id TEXT NOT NULL REFERENCES wake_schedules (id) ON DELETE CASCADE,
    weekday     INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    nearly      INTEGER NOT NULL,
    wake        INTEGER NOT NULL,
    bedtime     INTEGER NOT NULL,
    PRIMARY KEY (schedule_id, weekday)
) STRICT;

-- A one-day exception, keyed by the local date it applies to.
CREATE TABLE wake_exceptions (
    schedule_id TEXT NOT NULL REFERENCES wake_schedules (id) ON DELETE CASCADE,
    day         TEXT NOT NULL,
    nearly      INTEGER NOT NULL,
    wake        INTEGER NOT NULL,
    bedtime     INTEGER NOT NULL,
    PRIMARY KEY (schedule_id, day)
) STRICT;
