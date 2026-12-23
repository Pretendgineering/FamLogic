-- A person's own snooze of a task or event reminder (spec XC-SNOOZE). It changes only that person's reminder: it comes back at wake_at as an
-- ordinary notice, once (sent_at is set), and nothing shared is touched.
CREATE TABLE reminder_snoozes (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL,
    account_id TEXT NOT NULL,
    record_ref TEXT NOT NULL,
    category   TEXT NOT NULL,
    wake_at    TEXT NOT NULL,
    created_at TEXT NOT NULL,
    sent_at    TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;
CREATE INDEX reminder_snoozes_due ON reminder_snoozes (sent_at, wake_at);
CREATE INDEX reminder_snoozes_by_account ON reminder_snoozes (account_id, group_id, sent_at);
