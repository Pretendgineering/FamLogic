-- A routine can end when its person leaves a saved place (spec: a scheduled run closes at the first applicable
-- end: scheduled end, eligible completion or configured fence departure). The new column holds that place's id,
-- empty meaning no such rule. Safe for existing data: one column with an empty default.
ALTER TABLE routines ADD COLUMN ends_on_leaving TEXT NOT NULL DEFAULT '';
