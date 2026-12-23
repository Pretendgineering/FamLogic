-- Vaccination reminders (S23, spec 06AQ): one row per vaccine, person, due date
-- and stage, so a reminder is sent once and a restart or a second sweep never
-- tells anyone twice. A new due date starts again.
CREATE TABLE profile_vaccine_reminders (
    vaccine_id TEXT NOT NULL,
    account_id TEXT NOT NULL,
    due_on     TEXT NOT NULL,
    stage      TEXT NOT NULL,
    group_id   TEXT NOT NULL REFERENCES groups(id),
    sent_at    TEXT NOT NULL,
    PRIMARY KEY (vaccine_id, account_id, due_on, stage)
) STRICT;
