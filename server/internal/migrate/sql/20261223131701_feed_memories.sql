-- Feed Memories (S21, spec 06N): a person's own choices about the "on this day" look back at
-- posts from earlier years. Memories are on for everyone until they switch them off, and a person
-- can also hide one post, one person's posts or one day of the year. Additive: two new tables.
-- Nothing here touches a post; hiding only stops it appearing in that person's Memories.

CREATE TABLE feed_memory_prefs (
  membership_id TEXT PRIMARY KEY REFERENCES memberships (id),
  enabled       INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
  updated_at    TEXT NOT NULL
) STRICT;

CREATE TABLE feed_memory_hidden (
  membership_id TEXT NOT NULL REFERENCES memberships (id),
  kind          TEXT NOT NULL CHECK (kind IN ('post', 'person', 'date')),
  value         TEXT NOT NULL,
  PRIMARY KEY (membership_id, kind, value)
) STRICT;
