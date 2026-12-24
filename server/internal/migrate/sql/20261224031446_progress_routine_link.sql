-- Progress Tracker (S26): a count tracker may follow one of its owner's routines. Each finished run of
-- that routine adds one to the tracker for the day. Empty means the tracker is only filled by hand.
ALTER TABLE progress_trackers ADD COLUMN routine_id TEXT NOT NULL DEFAULT '';
