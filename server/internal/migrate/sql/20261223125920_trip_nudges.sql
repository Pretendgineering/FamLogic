-- Remembers which pre-trip reminders have gone to whom (S32), so a sweep that runs again tells nobody twice.
-- A new table only; nothing existing changes.
CREATE TABLE trip_nudges (
  trip_id    TEXT NOT NULL,
  account_id TEXT NOT NULL,
  kind       TEXT NOT NULL,
  group_id   TEXT NOT NULL,
  sent_at    TEXT NOT NULL,
  PRIMARY KEY (trip_id, account_id, kind)
) STRICT;
