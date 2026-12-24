-- Shared goals for the Progress Tracker (S26, spec 06AL, IDEA-224). Only additions: two columns with defaults
-- and two new tables, so every existing tracker behaves exactly as before. A private tracker with rows in
-- progress_goal_members is shared with those people; contribute says whether any group member who can see
-- a group goal may add to it; breakdown says whether each person's own total is shown (off by default);
-- milestones are labelled values along the way, reached when the total gets there.
ALTER TABLE progress_trackers ADD COLUMN contribute TEXT NOT NULL DEFAULT 'editors' CHECK (contribute IN ('editors', 'members'));
ALTER TABLE progress_trackers ADD COLUMN breakdown INTEGER NOT NULL DEFAULT 0 CHECK (breakdown IN (0, 1));

CREATE TABLE progress_goal_members (
    tracker_id TEXT NOT NULL REFERENCES progress_trackers (id) ON DELETE CASCADE,
    member_id  TEXT NOT NULL,
    can_add    INTEGER NOT NULL DEFAULT 0 CHECK (can_add IN (0, 1)),
    PRIMARY KEY (tracker_id, member_id)
) STRICT;

CREATE TABLE progress_milestones (
    id         TEXT PRIMARY KEY,
    tracker_id TEXT NOT NULL REFERENCES progress_trackers (id) ON DELETE CASCADE,
    label      TEXT NOT NULL,
    at         REAL NOT NULL,
    position   INTEGER NOT NULL
) STRICT;
CREATE INDEX progress_milestones_by_tracker ON progress_milestones (tracker_id, position);
