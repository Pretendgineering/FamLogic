-- Refill reminders (S29, spec 06AS): one row per medicine, person, refill day and stage, so a
-- reminder is sent once and a restart or a second sweep never tells anyone twice. A new refill
-- day starts again. The medicine's name is never copied here.
CREATE TABLE health_refill_reminders (
    medicine_id TEXT NOT NULL,
    account_id  TEXT NOT NULL,
    refill_on   TEXT NOT NULL,
    stage       TEXT NOT NULL,
    group_id    TEXT NOT NULL REFERENCES groups(id),
    sent_at     TEXT NOT NULL,
    PRIMARY KEY (medicine_id, account_id, refill_on, stage)
) STRICT;
