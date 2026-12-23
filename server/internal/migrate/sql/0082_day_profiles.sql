-- Day Profiles (XC-DAYPROFILES): what kind of day it is for a person or for the whole group (school day, holiday,
-- night shift, sick day, custody day, away). This only stores the kinds of day and when they apply; nothing else
-- reads it yet.

CREATE TABLE day_profiles (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    name       TEXT NOT NULL,
    name_key   TEXT NOT NULL,                 -- lower-case name, so two profiles cannot share one
    color      TEXT NOT NULL,
    icon       TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    retired_at TEXT
) STRICT;
CREATE UNIQUE INDEX day_profiles_name ON day_profiles (group_id, name_key) WHERE retired_at IS NULL;

-- A recurring or dated assignment. subject_id is a membership, or empty for the whole group. weekdays is a bit
-- mask (bit 0 is Monday), 0 meaning every day; from_day and to_day (2026-12-25) are empty when open.
CREATE TABLE day_profile_rules (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    subject_id TEXT NOT NULL,
    profile_id TEXT NOT NULL REFERENCES day_profiles (id),
    weekdays   INTEGER NOT NULL CHECK (weekdays BETWEEN 0 AND 127),
    from_day   TEXT NOT NULL DEFAULT '',
    to_day     TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX day_profile_rules_by_group ON day_profile_rules (group_id, subject_id);

-- A temporary override for a span of dates. It sits above every rule and leaves the rules as they are.
CREATE TABLE day_profile_overrides (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    subject_id TEXT NOT NULL,
    profile_id TEXT NOT NULL REFERENCES day_profiles (id),
    from_day   TEXT NOT NULL,
    to_day     TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX day_profile_overrides_by_group ON day_profile_overrides (group_id, subject_id);
