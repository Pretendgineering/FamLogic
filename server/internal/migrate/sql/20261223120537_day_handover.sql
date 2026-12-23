-- A kind of day can be marked as a handover: a change into or out of it is a change of home (a shared-care
-- schedule), so the people who may read that person's days get a reminder the day before. Off for every
-- kind that exists.
ALTER TABLE day_profiles ADD COLUMN handover INTEGER NOT NULL DEFAULT 0;

-- One reminder per person, subject and date, so a sweep that runs twice tells nobody twice.
CREATE TABLE day_handover_notices (
    subject_id TEXT NOT NULL,
    day        TEXT NOT NULL,
    account_id TEXT NOT NULL,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    sent_at    TEXT NOT NULL,
    PRIMARY KEY (subject_id, day, account_id)
) STRICT;
