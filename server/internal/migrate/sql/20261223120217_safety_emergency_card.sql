-- Emergency card (S20, spec 06K): a person's own conditions, allergies, medications and notes, sealed;
-- who may read it is its own list, independent of every other permission; each read by someone else is
-- logged so the owner can see it. The lock-screen flag is only stored here: a phone decides what to show.
CREATE TABLE safety_emergency_cards (
  group_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  sealed BLOB NOT NULL,
  lock_screen INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (group_id, membership_id)
) STRICT;

CREATE TABLE safety_emergency_viewers (
  group_id TEXT NOT NULL,
  owner_id TEXT NOT NULL,
  viewer_id TEXT NOT NULL,
  PRIMARY KEY (group_id, owner_id, viewer_id)
) STRICT;

CREATE TABLE safety_emergency_views (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  owner_id TEXT NOT NULL,
  viewer_id TEXT NOT NULL,
  at TEXT NOT NULL
) STRICT;
CREATE INDEX safety_emergency_views_owner ON safety_emergency_views (group_id, owner_id, at);
