-- Per-group Feed settings (S21, spec 06N): how long the Activity list reaches back. A group with no
-- row keeps today's 90 days. Only the Activity list is shortened or lengthened; the records it
-- shows are never touched. Only adds a table.
CREATE TABLE feed_settings (
  group_id      TEXT PRIMARY KEY REFERENCES groups (id),
  activity_days INTEGER NOT NULL,
  updated_by    TEXT NOT NULL,
  updated_at    TEXT NOT NULL
);
