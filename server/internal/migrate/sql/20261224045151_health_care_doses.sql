-- Health care grants (S29 task 6): a carer a person has allowed to log doses can record that a dose was given.
-- The dose belongs to the person's history and says who gave it; the carer reads and changes nothing else.
ALTER TABLE health_care_grants ADD COLUMN can_log_doses INTEGER NOT NULL DEFAULT 0 CHECK (can_log_doses IN (0, 1));

CREATE TABLE health_care_doses (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    subject_id  TEXT NOT NULL REFERENCES memberships (id),
    medicine_id TEXT NOT NULL,
    carer_id    TEXT NOT NULL REFERENCES memberships (id),
    at          TEXT NOT NULL,
    outcome     TEXT NOT NULL CHECK (outcome IN ('taken', 'skipped')),
    note        TEXT NOT NULL DEFAULT '',
    change_id   TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    UNIQUE (carer_id, change_id)
) STRICT;
CREATE INDEX health_care_doses_by_medicine ON health_care_doses (group_id, subject_id, medicine_id);
