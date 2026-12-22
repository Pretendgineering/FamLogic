-- Seasonal chores and the fairness view (S14, spec 06W, IDEA-101 and IDEA-111).
-- A season is a yearly range of month-day pairs in the chore's own time zone; it
-- may wrap the new year. Out-of-season runs are simply not made, so history
-- stays. The effort fields let the fairness view weigh a chore by minutes or by
-- a weight; each group chooses which measure the weekly view uses.

ALTER TABLE chore_settings ADD COLUMN season_from TEXT NOT NULL DEFAULT '';
ALTER TABLE chore_settings ADD COLUMN season_to TEXT NOT NULL DEFAULT '';
ALTER TABLE chore_settings ADD COLUMN effort_min INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_settings ADD COLUMN effort_weight INTEGER NOT NULL DEFAULT 1;

CREATE TABLE chore_fairness (
    group_id   TEXT PRIMARY KEY REFERENCES groups (id),
    measure    TEXT NOT NULL CHECK (measure IN ('count', 'minutes', 'weight', 'stars')),
    updated_by TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;
