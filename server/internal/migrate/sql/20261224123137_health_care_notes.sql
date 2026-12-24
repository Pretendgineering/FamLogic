-- Health care grants (S29 task 7): a grant can also let a carer read a person's visit notes and illness episodes,
-- and add them. Both are off on every grant that exists. What a carer adds is kept apart from the person's own
-- records and says who added it.
ALTER TABLE health_care_grants ADD COLUMN can_read_episodes INTEGER NOT NULL DEFAULT 0 CHECK (can_read_episodes IN (0, 1));
ALTER TABLE health_care_grants ADD COLUMN can_add_episodes INTEGER NOT NULL DEFAULT 0 CHECK (can_add_episodes IN (0, 1));

CREATE TABLE health_care_notes (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    subject_id TEXT NOT NULL REFERENCES memberships (id),
    carer_id   TEXT NOT NULL REFERENCES memberships (id),
    kind       TEXT NOT NULL CHECK (kind IN ('appointment', 'illness')),
    body       TEXT NOT NULL,
    change_id  TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (carer_id, change_id)
) STRICT;
CREATE INDEX health_care_notes_by_subject ON health_care_notes (group_id, subject_id, kind);
