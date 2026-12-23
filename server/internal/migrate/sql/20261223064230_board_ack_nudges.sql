-- Reminders and escalation for notices that ask to be acknowledged by a deadline (S21, spec 06O,
-- IDEA-070). One row per person per kind of nudge, so each is sent once however often the sweep
-- runs. Only adds a table; nothing existing changes.
CREATE TABLE board_notice_nudges (
  notice_id  TEXT NOT NULL,
  account_id TEXT NOT NULL,
  kind       TEXT NOT NULL,
  group_id   TEXT NOT NULL REFERENCES groups (id),
  sent_at    TEXT NOT NULL,
  PRIMARY KEY (notice_id, account_id, kind)
);
