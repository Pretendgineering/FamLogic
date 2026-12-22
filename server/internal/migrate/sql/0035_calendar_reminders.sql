-- Which reminders have gone to whom (spec 06P, 12.7), so a reminder is sent
-- once per person per date however often the sweep runs or the server restarts.
CREATE TABLE calendar_reminders_sent (
    event_id     TEXT NOT NULL,
    occurrence   TEXT NOT NULL,
    lead_minutes INTEGER NOT NULL,
    member_id    TEXT NOT NULL,
    sent_at      TEXT NOT NULL,
    PRIMARY KEY (event_id, occurrence, lead_minutes, member_id)
) STRICT, WITHOUT ROWID;
