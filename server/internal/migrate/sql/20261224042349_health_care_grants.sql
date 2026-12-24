-- Health care grants (S29 task 5, spec 06AS). A grant says one named carer may read some sections of one person's
-- private health records, and nothing else. It is named by the person themselves or, for someone who cannot end
-- access, by a Group Admin. Ending a grant keeps the row so the history of who could read what stays.
CREATE TABLE health_care_grants (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    subject_id TEXT NOT NULL REFERENCES memberships (id),
    carer_id   TEXT NOT NULL REFERENCES memberships (id),
    sections   TEXT NOT NULL,              -- JSON array: measure, water, sleep, medicines, conditions
    ends_on    TEXT NOT NULL DEFAULT '',   -- a day; empty means until it is ended
    named_by   TEXT NOT NULL REFERENCES memberships (id),
    created_at TEXT NOT NULL,
    ended_at   TEXT,
    ended_by   TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX health_care_by_subject ON health_care_grants (group_id, subject_id, ended_at);
CREATE INDEX health_care_by_carer ON health_care_grants (group_id, carer_id, ended_at);
