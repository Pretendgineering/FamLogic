-- Progress Tracker (S26): a count tracker may follow one of the group's chores, as it can follow a routine.
-- Each completion by its owner adds one for the day, and undoing the completion takes that one away.
ALTER TABLE progress_trackers ADD COLUMN chore_id TEXT NOT NULL DEFAULT '';
