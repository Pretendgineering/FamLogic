-- Rotation (S14, spec 06W): the weighted order, how the turn advances, who is
-- away, and one-off substitutes. The turn is a position in the weighted
-- sequence; occurrences remember where it was before and after them so that an
-- undone completion can give the turn back.

ALTER TABLE chore_settings ADD COLUMN weights TEXT NOT NULL DEFAULT '{}';
ALTER TABLE chore_settings ADD COLUMN advance TEXT NOT NULL DEFAULT 'schedule' CHECK (advance IN ('schedule', 'completion'));
ALTER TABLE chore_settings ADD COLUMN skip_unavailable INTEGER NOT NULL DEFAULT 1;
ALTER TABLE chore_settings ADD COLUMN rotation_pos INTEGER NOT NULL DEFAULT 0;

ALTER TABLE chore_occurrences ADD COLUMN rot_member TEXT NOT NULL DEFAULT '';
ALTER TABLE chore_occurrences ADD COLUMN rot_before INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_occurrences ADD COLUMN rot_after INTEGER NOT NULL DEFAULT 0;

-- A member who cannot do chores for a while (illness, a trip). Dates are
-- inclusive calendar dates, compared with the date of the occurrence in the
-- chore's own zone.
CREATE TABLE chore_absences (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    member_id   TEXT NOT NULL REFERENCES memberships (id),
    from_date   TEXT NOT NULL,
    until_date  TEXT NOT NULL,
    reason      TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL REFERENCES memberships (id),
    created_at  TEXT NOT NULL
) STRICT;

CREATE INDEX chore_absences_by_member ON chore_absences (group_id, member_id);

-- A one-off substitute for an occurrence that may not exist yet.
CREATE TABLE chore_substitutes (
    chore_id       TEXT NOT NULL REFERENCES chore_settings (chore_id),
    occurrence_key TEXT NOT NULL,
    member_id      TEXT NOT NULL REFERENCES memberships (id),
    set_by         TEXT NOT NULL REFERENCES memberships (id),
    set_at         TEXT NOT NULL,
    PRIMARY KEY (chore_id, occurrence_key)
) STRICT;
