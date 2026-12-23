-- Wake Up Clock times and Timeline choice for a kind of day (Day Profiles, piece 2). Empty unless someone sets one, so a group
-- with no day profiles behaves exactly as before. The kind id is not private; which days of a person have
-- which kind is, and it is never stored here.
CREATE TABLE wake_kind_days (
    schedule_id TEXT NOT NULL REFERENCES wake_schedules (id) ON DELETE CASCADE,
    profile_id  TEXT NOT NULL REFERENCES day_profiles (id),
    nearly      INTEGER NOT NULL,
    wake        INTEGER NOT NULL,
    bedtime     INTEGER NOT NULL,
    PRIMARY KEY (schedule_id, profile_id)
) STRICT;

-- Which timeline a person follows on a day of a given kind. It comes before the weekday assignment, so on a
-- Sick day a person can follow a different timeline. Empty unless someone sets one.
CREATE TABLE timeline_kind_assignments (
    group_id    TEXT NOT NULL REFERENCES groups (id),
    subject     TEXT NOT NULL,      -- a membership id
    profile_id  TEXT NOT NULL REFERENCES day_profiles (id),
    timeline_id TEXT NOT NULL REFERENCES timelines (id),
    PRIMARY KEY (group_id, subject, profile_id)
) STRICT;
