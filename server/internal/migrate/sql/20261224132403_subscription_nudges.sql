-- Remembers which subscription reminders have gone to whom (S28), so a sweep that runs again tells nobody twice.
-- The key is the day the reminder is about (the trial's end, the renewal, the cancel-by day, or the review's
-- due day), so a changed date is told again. A new table only; nothing existing changes.
CREATE TABLE subscription_nudges (
  subscription_id TEXT NOT NULL,
  account_id      TEXT NOT NULL,
  kind            TEXT NOT NULL,
  key             TEXT NOT NULL,
  group_id        TEXT NOT NULL,
  sent_at         TEXT NOT NULL,
  PRIMARY KEY (subscription_id, account_id, kind, key)
) STRICT;
