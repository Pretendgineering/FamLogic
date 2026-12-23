-- A snooze can wait for the person to arrive at a saved place (spec XC-SNOOZE): place_id names it, and wake_at stays as the latest
-- moment it comes back, so a reminder is never lost while location is off.
ALTER TABLE reminder_snoozes ADD COLUMN place_id TEXT NOT NULL DEFAULT '';
CREATE INDEX reminder_snoozes_by_place ON reminder_snoozes (account_id, group_id, place_id, sent_at);
