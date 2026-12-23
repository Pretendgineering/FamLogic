-- Reminders before a task is due (Tasks, spec 06T). One row per reminder, person and due time, so a reminder goes out once and a changed due
-- time reminds again. held is 1 when the person's kind of day kept it back (Day Profiles, Proposed); it is never sent then, and the person can see it.
CREATE TABLE task_reminders_sent (
    task_id      TEXT NOT NULL,
    due          TEXT NOT NULL,
    lead_minutes INTEGER NOT NULL,
    member_id    TEXT NOT NULL,
    sent_at      TEXT NOT NULL,
    held         INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (task_id, due, lead_minutes, member_id)
) STRICT, WITHOUT ROWID;
