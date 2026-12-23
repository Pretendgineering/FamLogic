-- Feed Activity windows by kind of entry (S21, spec 06N): a group may give events, notices or completed tasks
-- their own window. An empty object keeps every kind on the group's one window, as before. Only adds a column;
-- like the window itself, it only decides what the Activity list shows and never touches a record.
ALTER TABLE feed_settings ADD COLUMN kind_days TEXT NOT NULL DEFAULT '{}';
