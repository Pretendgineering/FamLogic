-- Pet care log (S23, spec 06AQ): who fed, walked or medicated a pet and when,
-- so two people do not feed the same dog twice. Append-only by convention:
-- a mistake is answered with a new note, not an edit.

CREATE TABLE pet_care_log (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    profile_id TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('fed', 'walked', 'medicine', 'groomed', 'other')),
    note       TEXT NOT NULL DEFAULT '',
    by_member  TEXT NOT NULL REFERENCES memberships (id),
    at         TEXT NOT NULL,
    change_id  TEXT NOT NULL,
    UNIQUE (by_member, change_id)
) STRICT;

CREATE INDEX pet_care_log_by_pet ON pet_care_log (group_id, profile_id, at);
