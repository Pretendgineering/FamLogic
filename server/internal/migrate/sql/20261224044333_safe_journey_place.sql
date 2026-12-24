-- Safe Journey arrival detection (S20, spec 06J, IDEA-048). A journey can name a saved place as its destination; when the person
-- settles in at that place, outside every private zone, the journey ends as arrived and the watchers are told.
ALTER TABLE safety_journeys ADD COLUMN place_id TEXT NOT NULL DEFAULT '';
