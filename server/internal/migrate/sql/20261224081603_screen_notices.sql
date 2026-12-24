-- Messages and quiet time sent to shared screens from a person's phone or browser. Each row lasts a few minutes, is
-- addressed to every screen in the group or to the screens named, and can be cancelled. Nothing here is read by a
-- screen that is not in the group. New table only, so it is safe for a database that already holds data.
CREATE TABLE screen_notices (
  id           TEXT PRIMARY KEY,
  group_id     TEXT NOT NULL,
  kind         TEXT NOT NULL CHECK (kind IN ('message', 'quiet')),
  body         TEXT NOT NULL DEFAULT '',
  display_ids  TEXT NOT NULL DEFAULT '[]',
  created_by   TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  ends_at      TEXT NOT NULL,
  cancelled_at TEXT
) STRICT;
CREATE INDEX screen_notices_active ON screen_notices (group_id, ends_at);
